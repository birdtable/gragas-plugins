#!/bin/sh
# sh gate/record-answers.sh, on a trial branch alone and never landed: after the record, the log says what
# it wrote and how each recording differs from those in the tree, since no recording is kept.
set -u
dir=plugins/eslint/3.0.0/testdata
git add --intent-to-add "$dir" || exit 1
echo "record-answers: the files the run changed or made:"
git status --porcelain --untracked-files=all -- . | head -n 80
for new in "$dir"/recordings/10.16.0/*; do
  [ -f "$new" ] || { echo "record-answers: no recording of 10.16.0"; break; }
  name="${new##*/}"
  for old in 10.15.0 10.13.0; do
    was="$dir/recordings/$old/$name"
    if [ ! -f "$was" ]; then
      echo "record-answers: 10.16.0/$name: $old has no such file"
    elif cmp -s "$was" "$new"; then
      echo "record-answers: 10.16.0/$name: equals $old"
    else
      echo "record-answers: 10.16.0/$name: differs from $old:"
      diff -u "$was" "$new" | head -c 6000
      echo
    fi
  done
done
echo "record-answers: the changes to what the tree already held, and the new files:"
git diff --no-color -- "$dir" | head -c 30000
