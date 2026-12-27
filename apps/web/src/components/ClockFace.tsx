interface ClockFaceProps {
  hour: number;
  minute: number;
  highlightRoomHour?: number;
  size?: number;
}

export function ClockFace({ hour, minute, highlightRoomHour, size = 210 }: ClockFaceProps) {
  const cx = 100;
  const cy = 100;
  const hourAngle = ((hour % 12) + minute / 60) * 30 - 90;
  const minuteAngle = minute * 6 - 90;

  const toXY = (angleDeg: number, r: number) => {
    const rad = (angleDeg * Math.PI) / 180;
    return { x: cx + r * Math.cos(rad), y: cy + r * Math.sin(rad) };
  };

  const hourTip = toXY(hourAngle, 46);
  const minuteTip = toXY(minuteAngle, 68);

  const renderRoomArc = () => {
    if (highlightRoomHour == null) return null;
    const startDeg = (highlightRoomHour % 12) * 30 - 90;
    const endDeg = startDeg + 30;
    const p1 = toXY(startDeg, 86);
    const p2 = toXY(endDeg, 86);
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
      <circle cx={cx} cy={cy} r="94" fill="#ffffff" stroke="#c084fc" strokeWidth="8" />
      {renderRoomArc()}
      {Array.from({ length: 12 }, (_, idx) => {
        const num = idx + 1;
        const pos = toXY(num * 30 - 90, 74);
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
