/** The look every chart in the report shares. */
export const AXIS = { tick: { fill: 'var(--muted)', fontSize: 12 }, tickLine: false } as const
export const GRID = { stroke: 'var(--border)', strokeWidth: 1, vertical: false } as const
export const CURSOR = { stroke: 'var(--muted)', strokeWidth: 1 } as const
/** The name of the axis along the bottom. */
export const axisName = (value: string) => ({ value, position: 'insideBottom', offset: -10, fill: 'var(--muted)', fontSize: 12 }) as const
