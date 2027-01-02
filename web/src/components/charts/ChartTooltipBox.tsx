/** The inverted look of the shared Tooltip, for every chart. */
export function ChartTooltipBox({
  title,
  rows,
}: {
  title: string;
  rows: Array<{ label: string; value: string; color?: string }>;
}) {
  return (
    <div className="label-13 min-w-[164px] space-y-1 rounded-md bg-gray-1000 px-3 py-2 tabular-nums text-background-100">
      <div>{title}</div>
      {rows.map((row) => (
        <div key={row.label} className="flex items-center justify-between gap-4">
          <span className="inline-flex items-center gap-1.5">
            {row.color && <span className="h-2 w-2 rounded-full" style={{ background: row.color }} />}
            <span>{row.label}</span>
          </span>
          <span className="font-medium">{row.value}</span>
        </div>
      ))}
    </div>
  );
}
