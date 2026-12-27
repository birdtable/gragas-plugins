# Lays init --apply's "Add these to the project" block back out as one line a row, for the reader in person.sh.
# gragas prints the block set in by some blanks, the same for its every row, and breaks a row at 96 columns with the
# rest at that indent. A block printed at the margin passes as it is. A row that is neither a row of its own nor the
# rest of the one above is given to the reader marked "?", which it knows no kind for, so it is red.
function flush() { if (have) print held; have = 0 }
!inside && /^ *Add these to the project,/ {
  indent = match($0, /[^ ]/) - 1
  inside = indent > 0
  print substr($0, indent + 1)
  next
}
!inside { print; next }
/^ *$/ { flush(); inside = 0; print; next }
{
  row = substr($0, indent + 1)
  if (substr($0, 1, indent) !~ /^ *$/) { flush(); print "  ? " $0; next }
  if (row ~ /^ / || row ~ /^Or save / || row ~ /^Take these out,/) { flush(); held = row; have = 1 }
  else {
    split(row, word, " ")
    # The rest of a row only where its first word had no room left on the line above.
    if (have && length(above) + 1 + length(word[1]) > 96) held = held " " row
    else { flush(); print "  ? " row }
  }
  above = $0
}
END { flush() }
