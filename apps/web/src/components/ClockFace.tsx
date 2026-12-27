import {
  computeClockRoomArcAngles,
  computeHourHandAngleDeg,
  computeMinuteHandAngleDeg,
  polarToCartesian,
} from '../domain/geometry';

interface ClockFaceProps {
  hour: number;
  minute: number;
  highlightRoomHour?: number;
  size?: number;
}

const CLOCK_NUMBERS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12] as const;

export function ClockFace({ hour, minute, highlightRoomHour, size = 210 }: ClockFaceProps) {
  const cx = 100;
  const cy = 100;
  const hourTip = polarToCartesian(cx, cy, computeHourHandAngleDeg(hour, minute), 46);
  const minuteTip = polarToCartesian(cx, cy, computeMinuteHandAngleDeg(minute), 68);

  const renderRoomArc = () => {
    if (highlightRoomHour == null) return null;
    const { startDeg, endDeg } = computeClockRoomArcAngles(highlightRoomHour);
    const p1 = polarToCartesian(cx, cy, startDeg, 86);
    const p2 = polarToCartesian(cx, cy, endDeg, 86);
    return (
      <path
        d={`M ${cx} ${cy} L ${p1.x} ${p1.y} A 86 86 0 0 1 ${p2.x} ${p2.y} Z`}
        fill="rgba(251, 191, 36, 0.35)"
        stroke="#f59e0b"
        strokeWidth="2"
        strokeDasharray="4 3"
      />
    );
  };

  return (
    <svg width={size} height={size} viewBox="0 0 200 200" className="drop-shadow-lg">
      <title>{`${hour}じ${minute}ふんのとけい`}</title>
      <circle cx={cx} cy={cy} r="94" fill="#ffffff" stroke="#c084fc" strokeWidth="8" />
      {renderRoomArc()}
      {CLOCK_NUMBERS.map((num) => {
        const pos = polarToCartesian(cx, cy, num * 30 - 90, 74);
        return (
          <text
            key={num}
            x={pos.x}
            y={pos.y}
            textAnchor="middle"
            dominantBaseline="central"
            fill="#475569"
            fontSize="16"
            fontWeight="800"
          >
            {num}
          </text>
        );
      })}
      <line
        x1={cx}
        y1={cy}
        x2={minuteTip.x}
        y2={minuteTip.y}
        stroke="#38bdf8"
        strokeWidth="5"
        strokeLinecap="round"
      />
      <line
        x1={cx}
        y1={cy}
        x2={hourTip.x}
        y2={hourTip.y}
        stroke="#f43f5e"
        strokeWidth="9"
        strokeLinecap="round"
      />
      <circle cx={cx} cy={cy} r="8" fill="#f43f5e" stroke="#ffffff" strokeWidth="3" />
    </svg>
  );
}
