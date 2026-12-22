import { shade, type Kit } from '../../lib/kits'
import type { Look } from '../../lib/looks'

const STEEL = '#c9d1db'
const SUNHAT = '#efe9da'

/**
 * A made-up head in profile, 0,0 at its middle and facing right: the skin,
 * hair, beard, nose, jaw and headwear this player has in the match.
 */
export function FigureHead({ look, helmeted, kit, light }: { look: Look; helmeted: boolean; kit: Kit; light: string }) {
  const { skin, hair } = look
  const wears = helmeted ? 'helmet' : look.headwear
  const tip = (6.7 + look.nose * 0.45).toFixed(2)
  const j = look.jaw * 0.45
  const chin = (6.9 + j).toFixed(2)
  const face = `M-4.7 1.2C-6.3 -2 -5.8 -7.3 0 -7.4C3.4 -7.4 4.9 -5.6 5 -3.2Q5.4 -2.4 4.9 -1.4L${tip} 1.3Q${tip} 2.2 5.4 2.3Q5.4 2.7 5.8 3.2Q5.5 3.6 5.7 4.1Q5.1 4.6 5.3 5.3Q5.4 ${chin} 3.4 ${chin}Q0.6 ${(6.2 + j).toFixed(2)} -1.7 ${(4.2 + j).toFixed(2)}Q-3.2 4.6 -4.7 1.2Z`
  /** A full one stands out from the jaw. */
  const out = look.beard === 'full' ? 0.5 : 0
  const beard = `M-1.5 0.6L-0.2 0.8Q0.2 3 2.4 3.3Q3.8 2.9 4.6 2.5L5.6 2.5L5.8 3.2L4.7 3.5L4.7 4L5.6 4.3Q5.3 4.8 5.5 5.4Q5.6 ${(6.9 + out + j).toFixed(2)} 3.4 ${(6.9 + out + j).toFixed(2)}Q0.3 ${(6.2 + out + j).toFixed(2)} -1.9 ${(4.4 + j).toFixed(2)}Z`
  // Down to the nape, round the ear, and a hairline over the temple.
  const crop = 'M4.9 -3.7C4.9 -8.3 -0.4 -8.9 -3.4 -7.2C-7 -5 -6.6 0 -4.9 2.9L-2.8 2.6Q-3.3 0 -2.3 -1.4L-0.6 -1.4L-0.4 1.1L0.4 0.8Q0.2 -1.8 1.2 -3Q3 -4.4 4.9 -3.7Z'
  const shaven = 'M4.9 -3.7C4.6 -6.2 3 -7.4 0 -7.4C-5.8 -7.3 -6.3 -2 -4.7 1.2L-2.9 1.6Q-3.3 0 -2.3 -1.4L-0.6 -1.4L-0.4 1.1L0.4 0.8Q0.2 -1.8 1.2 -3Q3 -4.4 4.9 -3.7Z'
  const long = 'M4.9 -3.7C4.9 -8.6 -0.4 -9.2 -3.6 -7.4C-7.4 -5 -7.4 2.5 -6.6 6.4Q-4.6 7.4 -2.6 6.2Q-2.2 3.4 -2.6 1.2L-2.3 -1.4L-0.6 -1.4L-0.4 1.1L0.4 0.8Q0.2 -1.8 1.2 -3Q3 -4.4 4.9 -3.7Z'
  const curly = 'M5.1 -3.6Q6.4 -5.2 4.9 -6.2Q5 -8 3.1 -8.2Q2 -9.8 0.2 -9Q-1.6 -10 -2.8 -8.6Q-4.8 -8.8 -5.3 -7Q-7.2 -6.4 -6.6 -4.4Q-7.8 -3 -6.6 -1.6Q-7 0.4 -5.5 1Q-5.4 2.6 -3.8 2.8L-2.8 2.4Q-3.3 0 -2.3 -1.4L-0.6 -1.4L-0.4 0.9L0.4 0.6Q0.2 -1.6 1.4 -2.8Q3.2 -3.9 5.1 -3.6Z'

  return (
    <g>
      <g data-part="face">
        <path d={face} fill={skin} />
        <path d={face} fill={light} opacity="0.6" />
        {/* Under the cheekbone, the jaw and the brow. */}
        <path d={`M-1.4 2.8Q1.4 4.6 4.6 5.6L5.3 5.4Q5.3 ${chin} 3.4 ${chin}Q0.6 ${(6.2 + j).toFixed(2)} -1.7 ${(4.2 + j).toFixed(2)}Z`} fill="#000" opacity="0.13" />
        <path d="M2 -1.3Q3.6 -2 4.9 -1.3Q4.6 -0.6 4.4 -0.4Q3.4 -1.2 2 -0.2Z" fill="#000" opacity="0.18" />
        <path d="M4.7 1.7Q4.2 1.4 4.4 2.2M5.9 2.1L5.3 1.9" stroke="#000" strokeOpacity="0.35" strokeWidth="0.4" fill="none" strokeLinecap="round" />
        <path d="M2.4 0.1Q3.5 -0.9 4.6 -0.1Q3.6 0.7 2.4 0.1Z" fill="#f1ece4" />
        <circle cx="4" cy="-0.1" r="0.55" fill="#21130c" />
        <path d="M2.2 0.1Q3.5 -1.1 4.7 -0.2" stroke="#150c08" strokeWidth="0.42" fill="none" strokeLinecap="round" />
        <path d="M1.8 -1.6Q3.3 -2.6 4.9 -1.9" stroke={hair} strokeWidth="0.85" fill="none" strokeLinecap="round" />
        <path d="M5.6 3.7Q4.9 3.9 4 3.6" stroke="#4a2018" strokeOpacity="0.8" strokeWidth="0.5" fill="none" strokeLinecap="round" />
        {look.style === 'shaved' && <path d={shaven} fill={hair} opacity="0.28" />}
        {look.style !== 'shaved' && <path d={look.style === 'long' ? long : look.style === 'curly' && wears === 'bare' ? curly : crop} fill={hair} />}
        <path d="M-0.4 -1.1C-1 -2.2 -2.9 -1.8 -2.7 0.3C-2.6 1.8 -1.9 2.9 -1.1 2.4C-0.6 2 -0.2 0.2 -0.4 -1.1Z" fill={shade(skin, -0.08)} />
        <path d="M-0.9 -0.7Q-2 -0.8 -1.9 0.5Q-1.3 0.8 -1.4 1.7" stroke="#000" strokeOpacity="0.32" strokeWidth="0.4" fill="none" strokeLinecap="round" />
      </g>
      {look.beard !== 'none' && <path data-part="beard" d={beard} fill={hair} opacity={look.beard === 'full' ? 0.94 : 0.36} />}
      {wears === 'bare' && look.style !== 'shaved' && (
        <path d="M-4.6 -5.6Q-1.6 -8 2.6 -6.8M-5.4 -3.2Q-3.4 -6.2 0.4 -5.6" stroke="#fff" strokeOpacity="0.16" strokeWidth="0.7" fill="none" strokeLinecap="round" />
      )}

      {wears === 'helmet' && (
        <g data-part="helmet">
          <path d={DOME} fill={kit.helmet} />
          <path d={DOME} fill={light} />
          <path d="M-4.4 -6.4Q-0.6 -9.8 3.6 -7.2" stroke="#fff" strokeOpacity="0.36" strokeWidth="0.9" fill="none" strokeLinecap="round" />
          <path d="M-2.6 -3.6L-0.2 -3.8M-3 -2.4L-0.6 -2.6" stroke="#000" strokeOpacity="0.4" strokeWidth="0.6" strokeLinecap="round" />
          <path d="M-0.4 -3.2Q5.6 -4 10 -2.2Q10.6 -1.5 9.6 -1.3Q5 -2.4 -0.4 -1.7Z" fill={shade(kit.helmet, 0.35)} />
          <circle cx="3.2" cy="-5.6" r="1.2" fill={kit.trim} />
          <path d="M-0.9 1.1Q4.8 0.9 8.6 1.5M-0.9 3Q4.6 3.1 8.4 3.7M-1 4.8Q3.6 6.6 7.5 6M8.9 -1.3Q9.3 3 7.5 6M5.9 -1.7Q6.6 2.6 5 6.2" stroke="#1c232d" strokeOpacity="0.35" strokeWidth="1" fill="none" strokeLinecap="round" />
          <path d="M-0.9 0.9Q4.8 0.7 8.6 1.3M-0.9 2.8Q4.6 2.9 8.4 3.5M-1 4.6Q3.6 6.4 7.5 5.8M8.9 -1.5Q9.3 2.8 7.5 5.8M5.9 -1.9Q6.6 2.4 5 6" stroke={STEEL} strokeWidth="0.6" fill="none" strokeLinecap="round" />
        </g>
      )}
      {wears === 'cap' && (
        <g data-part="cap">
          <path d="M1.2 -2.4Q4 -3 5 -2.6L4.9 -1.6Q3.2 -2 1.4 -1.4Z" fill="#000" opacity="0.2" />
          <path d={CAP} fill={kit.helmet} />
          <path d={CAP} fill={light} />
          <path d="M-0.6 -8.9Q-2.4 -6.4 -2.4 -2.9M-0.6 -8.9Q2.4 -7.4 3 -3.4" stroke="#000" strokeOpacity="0.25" strokeWidth="0.4" fill="none" />
          <path d="M2.6 -3.9Q8.2 -4.9 11.2 -2.2Q11.2 -1.3 10 -1.5Q6.2 -2.9 2.4 -2.5Z" fill={shade(kit.helmet, 0.3)} />
          <circle cx="3" cy="-5.7" r="1.15" fill={kit.trim} />
        </g>
      )}
      {wears === 'hat' && (
        <g data-part="hat">
          <path d="M-3 -2.6H5L4.9 -0.9Q1 -2 -3 -1.2Z" fill="#000" opacity="0.22" />
          <path d={CROWN} fill={SUNHAT} />
          <path d={CROWN} fill={light} />
          <path d="M-6.2 -5.2Q0 -4 5.8 -5.3L5.8 -3.9Q0 -2.6 -6.1 -3.7Z" fill={kit.trim} opacity="0.9" />
          <path d="M-9.8 -1.7Q-7.4 -3.7 -5.9 -3.9Q0 -3 5.7 -4Q8.6 -3.5 10.7 -1.3Q10.6 -0.5 9.4 -0.8Q0.4 -2.9 -8.8 -0.9Q-10 -0.8 -9.8 -1.7Z" fill={shade(SUNHAT, -0.05)} stroke="#8d8672" strokeOpacity="0.5" strokeWidth="0.35" />
        </g>
      )}
    </g>
  )
}

const DOME = 'M-7 0.9C-8.2 -11.2 5.8 -12.2 7 -3L6.9 -2L-0.5 -1.5L-0.8 4.6Q-4.6 5.4 -5.9 3.2Z'
const CAP = 'M-6.4 -2.2C-7 -10.6 4.6 -11.2 5.8 -3.4Q0 -4.4 -6.4 -2.2Z'
const CROWN = 'M-6.1 -3.6C-6.5 -8.4 -4.4 -10.2 -0.2 -10.2C4.2 -10.2 5.9 -8.4 5.8 -3.8Q0 -2.6 -6.1 -3.6Z'
