#!/bin/sh
# sh gate/export.sh <commit> <folder>: the push's export of a commit, for the members to read.
#
# It makes <folder> a detached worktree of <commit> with no checkout, reads the commit's tree into
# the worktree's own index and writes every file of it with git checkout-index, one process for the
# whole tree. A plain checkout would not do: it applies a smudge filter, an eol, ident or
# working-tree-encoding attribute and sparse checkout, so the members would read bytes the commit
# does not hold. So attributes are read from the empty tree (GIT_ATTR_SOURCE), no attributes file
# or line-ending setting is read, and the index is read with sparse checkout off. export-ignore does
# not apply, since nothing is archived. Then it proves the folder against the tree, every file byte
# for byte and nothing more, and is red on a difference: that proof, not the settings, is the
# guarantee. An attribute in the clone's info/attributes that changes a file's bytes is red too.
#
# The members keep git in the folder: its HEAD is the commit, and its index holds the commit's
# tree with no mark on any file. The caller removes the folder with git worktree remove.
#
# A push never reads replace refs, so neither does the export: with them read, ls-tree, cat-file
# and the proof would all see another commit's tree than the one pushed. A grafts file and a
# shallow clone change a commit's parents and have no switch, so they are refused.
set -eu
GIT_NO_REPLACE_OBJECTS=1
export GIT_NO_REPLACE_OBJECTS
bad() { echo "export: $*: nothing is pushed" >&2; exit 1; }
[ $# -eq 2 ] || { echo "export: usage: sh gate/export.sh <commit> <folder>" >&2; exit 2; }
[ -z "${GIT_GRAFT_FILE:-}" ] || bad "GIT_GRAFT_FILE is set, which changes a commit's parents"
grafts="$(git rev-parse --git-path info/grafts)"
[ ! -e "$grafts" ] && [ ! -L "$grafts" ] || bad "$grafts exists, which changes a commit's parents"
[ "$(git rev-parse --is-shallow-repository)" = false ] || bad "the clone is shallow, which hides a commit's parents"
commit="$(git rev-parse --verify --quiet "$1^{commit}")" || bad "$1 is not a commit"
dest="$2"
list="$(mktemp "${TMPDIR:-/tmp}/gragas-plugins-tree.XXXXXX")"
files="$list.files"
shas="$list.shas"
got="$list.got"
trap 'rm -f "$list" "$files" "$shas" "$got"' EXIT
git -c core.quotePath=false ls-tree -r --full-tree "$commit" > "$list"
git worktree add --quiet --detach --no-checkout "$dest" "$commit"

cd "$dest"
# The caller's git variables would point git back at its own working tree and index.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR GIT_PREFIX \
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_CONFIG GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT
umask 022

# A path is written only inside the folder, and never as git's own.
safe() {
  case "$1" in ""|/*|\"*) bad "the path '$1' is empty, absolute or one git quotes" ;; esac
  case "/$1/" in */./*|*/../*|*//*) bad "the path '$1' has a . or .. part" ;; esac
  case "/$1/" in */.[Gg][Ii][Tt]/*) bad "the path '$1' has a .git part" ;; esac
}

# Every path is judged before anything is written. A path met twice (two paths that differ only in
# case, on this file system) is red: checkout-index does not overwrite.
while IFS= read -r line; do
  path="${line#*	}"
  safe "$path"
done < "$list"

# The index: the commit's tree, read with sparse checkout off, so no file is marked.
git read-tree --no-sparse-checkout "$commit"
marked="$(git ls-files -v | awk '$1 != "H"')"
[ -z "$marked" ] || bad "the export's index marks a file: $marked"
empty="$(git hash-object -t tree --stdin < /dev/null)"
GIT_ATTR_SOURCE="$empty" git -c core.attributesFile=/dev/null -c core.autocrlf=false -c core.eol=lf \
  -c core.symlinks=true -c core.fileMode=true checkout-index --all || bad "the files could not be written"

# The proof: each file is its blob, with its mode, and the folder holds no other file. The files are
# hashed by one git, in the order of the list.
want=0
: > "$files"
: > "$shas"
while IFS= read -r line; do
  meta="${line%%	*}"; path="${line#*	}"; mode="${meta%% *}"; sha="${meta##* }"
  case "$mode" in
    100644|100755)
      want=$((want + 1))
      [ -f "$path" ] && [ ! -L "$path" ] || bad "$path is not a file in the export"
      printf '%s\n' "$path" >> "$files"
      printf '%s\n' "$sha" >> "$shas"
      if [ "$mode" = 100755 ]; then [ -x "$path" ] || bad "$path lost its x bit"; else [ ! -x "$path" ] || bad "$path gained an x bit"; fi ;;
    120000)
      want=$((want + 1))
      [ -L "$path" ] || bad "$path is not a link in the export"
      [ "$(printf '%s' "$(readlink -- "$path")" | git hash-object --stdin)" = "$sha" ] || bad "$path does not point where its blob says" ;;
    160000) [ -d "$path" ] || bad "$path is not a folder in the export" ;;
    *) bad "$path has the mode $mode, which the export does not know" ;;
  esac
done < "$list"
git hash-object --no-filters --stdin-paths < "$files" > "$got" || bad "the files could not be hashed"
cmp -s "$shas" "$got" || bad "a file is not its blob: $(paste "$files" "$shas" "$got" | awk -F '\t' '$2 != $3 { print $1; exit }')"
have="$(find . -path ./.git -prune -o \( -type f -o -type l \) -print | wc -l | tr -d ' ')"
[ "$have" -eq "$want" ] || bad "the export holds $have files and the tree $want"
