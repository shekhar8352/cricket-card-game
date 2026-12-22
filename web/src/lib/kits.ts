/** What each country plays in, on the cards and in the match. */
export interface Kit { shirt: string; trim: string; helmet: string; trousers: string }

export const KITS: Record<string, Kit> = {
  IND: { shirt: '#1f4fbf', trim: '#ff9933', helmet: '#0b2a6b', trousers: '#16388a' },
  AUS: { shirt: '#f5c518', trim: '#0b5d3b', helmet: '#0b5d3b', trousers: '#d9a90b' },
  ENG: { shirt: '#1c3f94', trim: '#d4202f', helmet: '#0b1f4d', trousers: '#142e6e' },
  SA: { shirt: '#0b7a3b', trim: '#f2c200', helmet: '#064d25', trousers: '#085c2c' },
  NZ: { shirt: '#24272d', trim: '#c3c9d1', helmet: '#0c0d10', trousers: '#191b20' },
  SL: { shirt: '#1747a6', trim: '#f2c200', helmet: '#0d2b6b', trousers: '#103680' },
  WI: { shirt: '#7b1630', trim: '#f2c200', helmet: '#4a0d1d', trousers: '#5c1024' },
  BAN: { shirt: '#0a6b3d', trim: '#d6262c', helmet: '#063f24', trousers: '#07522f' },
  AFG: { shirt: '#1956c6', trim: '#d6262c', helmet: '#0d2b6b', trousers: '#12419a' },
  PAK: { shirt: '#0f7a3a', trim: '#ffffff', helmet: '#064d25', trousers: '#0b5c2c' },
}
export const DEFAULT_KIT: Kit = { shirt: '#475569', trim: '#e2e8f0', helmet: '#1e293b', trousers: '#334155' }

export function shade(hex: string, amt: number) {
  const n = parseInt(hex.slice(1), 16)
  const ch = (v: number) => Math.max(0, Math.min(255, Math.round(v * (1 + amt))))
  const r = ch(n >> 16), g = ch((n >> 8) & 255), b = ch(n & 255)
  return `#${((r << 16) | (g << 8) | b).toString(16).padStart(6, '0')}`
}

/** One made-up skin tone for every made-up face. */
export const SKIN = '#b57f55'
