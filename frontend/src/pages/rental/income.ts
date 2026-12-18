export function rentSeries(days: { NetFen: number }[]) {
  let total = 0;
  const cumulative = days.map(({ NetFen }) => (total += NetFen));
  return [
    {
      type: 'bar',
      name: '每日净租金',
      data: days.map((d) => d.NetFen),
      itemStyle: { color: '#9cc6ed' },
    },
    {
      type: 'line',
      name: '区间累计净租金',
      data: cumulative,
      smooth: false,
      itemStyle: { color: '#1466a5' },
    },
  ];
}
