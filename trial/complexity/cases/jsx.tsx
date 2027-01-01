export function List({ rows, open, pick }: { rows: number[]; open: boolean; pick: (n: number) => void }) {
  return (
    <ul>
      {open &&
        rows.map((r) => (
          <li
            key={r}
            onClick={() => {
              if (r > 0) {
                pick(r)
              } else if (r < 0) {
                pick(-r)
              }
            }}
          >
            {r > 1 ? (r > 2 ? 'many' : 'two') : 'one'}
          </li>
        ))}
      {!open && <li>closed</li>}
    </ul>
  )
}
