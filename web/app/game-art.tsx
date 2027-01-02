"use client";
/** Original lightweight game illustrations. Every path is local SVG; no art requests. */
import { useId, type ReactNode } from "react";

const shapes: Record<string, string> = {
  S: "M26 3C20 11 5 19 5 30c0 12 13 16 21 7 8 9 21 5 21-7C47 19 32 11 26 3ZM22 34c0 9-4 13-9 16h26c-5-3-9-7-9-16Z",
  H: "M26 49 6 29C-3 17 4 5 15 5c5 0 9 3 11 8 2-5 6-8 11-8 11 0 18 12 9 24Z",
  D: "M26 2 49 26 26 50 3 26Z",
  C: "M26 3c-11 0-17 13-9 21C4 18-3 34 8 41c6 4 12 3 17-3-1 6-5 10-10 13h22c-5-3-9-7-10-13 5 6 11 7 17 3 11-7 4-23-9-17 8-8 2-21-9-21Z",
};
function Suit({
  s,
  x,
  y,
  scale = 1,
  flip = false,
}: {
  s: string;
  x: number;
  y: number;
  scale?: number;
  flip?: boolean;
}) {
  return (
    <g
      transform={`translate(${x} ${y}) rotate(${flip ? 180 : 0}) scale(${scale}) translate(-26 -26)`}
    >
      <path d={shapes[s] || shapes.S} fill="currentColor" />
    </g>
  );
}
const positions: Record<string, [number, number][]> = {
  "2": [
    [26, 13],
    [26, 67],
  ],
  "3": [
    [26, 13],
    [26, 40],
    [26, 67],
  ],
  "4": [
    [14, 14],
    [38, 14],
    [14, 66],
    [38, 66],
  ],
  "5": [
    [14, 14],
    [38, 14],
    [26, 40],
    [14, 66],
    [38, 66],
  ],
  "6": [
    [14, 14],
    [38, 14],
    [14, 40],
    [38, 40],
    [14, 66],
    [38, 66],
  ],
  "7": [
    [14, 14],
    [38, 14],
    [26, 27],
    [14, 40],
    [38, 40],
    [14, 66],
    [38, 66],
  ],
  "8": [
    [14, 14],
    [38, 14],
    [26, 27],
    [14, 40],
    [38, 40],
    [26, 53],
    [14, 66],
    [38, 66],
  ],
  "9": [
    [14, 11],
    [38, 11],
    [14, 30],
    [38, 30],
    [26, 40],
    [14, 50],
    [38, 50],
    [14, 69],
    [38, 69],
  ],
  "10": [
    [14, 11],
    [38, 11],
    [26, 20],
    [14, 30],
    [38, 30],
    [14, 50],
    [38, 50],
    [26, 60],
    [14, 69],
    [38, 69],
  ],
};
function Court({ rank, s }: { rank: string; s: string }) {
  const crown =
    rank === "K"
      ? "M13 18 9 6 18 12 26 3 34 12 43 6 39 18Z"
      : rank === "Q"
        ? "M13 18 9 9 17 13 21 5 26 12 31 5 35 13 43 9 39 18Z"
        : "M12 17Q10 4 23 9L35 4 43 17Z";
  return (
    <g stroke="#422e28" strokeWidth="1" strokeLinejoin="round">
      <path d="M4 35Q8 25 19 23h14q11 2 15 12l-8 5H12Z" fill="#315571" />
      <path d="M11 35 19 25 26 35 33 25 41 35" fill="#ddaf54" />
      <path d="M19 18v6l7 7 7-7v-6" fill="#ecc996" />
      <ellipse cx="26" cy="17" rx="8" ry="10" fill="#f2d5a5" />
      <path d="M21 17h1m8 0h1m-6 4h3" fill="none" strokeLinecap="round" />
      <path d={crown} fill="#ddaf54" />
      <path d="M14 17h24" stroke="#884229" strokeWidth="2" />
      <path d="M8 35 44 35 26 40Z" fill="#f5ebc8" />
      <g stroke="none">
        <Suit s={s} x={26} y={35} scale={0.15} />
      </g>
    </g>
  );
}
export function CardFaceArt({ rank, s }: { rank: string; s: string }) {
  const p = positions[rank];
  return (
    <svg
      className="card-face-art"
      viewBox="0 0 52 80"
      aria-hidden="true"
      focusable="false"
    >
      {p ? (
        p.map(([x, y], i) => (
          <Suit
            s={s}
            x={x}
            y={y}
            scale={p.length > 8 ? 0.19 : 0.23}
            flip={y > 40}
            key={i}
          />
        ))
      ) : rank === "A" ? (
        <>
          <path
            d="M26 12 44 40 26 68 8 40Z"
            fill="none"
            stroke="currentColor"
            strokeOpacity=".18"
          />
          <Suit s={s} x={26} y={40} scale={0.67} />
        </>
      ) : (
        <>
          <rect
            x="3"
            y="2"
            width="46"
            height="76"
            rx="6"
            fill="#f5ead1"
            stroke="#cfba88"
            strokeWidth=".8"
          />
          <Court rank={rank} s={s} />
          <g transform="translate(52 80) rotate(180)">
            <Court rank={rank} s={s} />
          </g>
          <path d="M5 40h42" stroke="#b39865" strokeWidth=".6" />
        </>
      )}
    </svg>
  );
}
function dot(x: number, y: number, r: number, fill: string, key?: number) {
  return (
    <circle
      key={key}
      cx={x}
      cy={y}
      r={r}
      fill={fill}
      stroke="#f8eaca"
      strokeWidth=".6"
    />
  );
}
function card(x: number, y: number, rotate: number, s: string, rank: string) {
  return (
    <g transform={`translate(${x} ${y}) rotate(${rotate})`}>
      <rect
        x="-8"
        y="-12"
        width="16"
        height="24"
        rx="2.5"
        fill="#fff7de"
        stroke="#8d735a"
      />
      <text
        x="-5.8"
        y="-5.9"
        fontSize="5.6"
        fontWeight="800"
        fill={s === "H" || s === "D" ? "#a73043" : "#182536"}
      >
        {rank}
      </text>
      <g color={s === "H" || s === "D" ? "#b02b47" : "#182536"}>
        <Suit s={s} x={0} y={2} scale={0.2} />
      </g>
    </g>
  );
}
export function GameArtIcon({ kind }: { kind: string }) {
  let art: ReactNode;
  switch (kind) {
    case "tic-tac-toe":
      art = (
        <>
          <rect
            x="5"
            y="5"
            width="38"
            height="38"
            rx="6"
            fill="#e6b778"
            stroke="#7b482a"
            strokeWidth="2"
          />
          <path
            d="M18 7v34M30 7v34M7 18h34M7 30h34"
            stroke="#9a6337"
            strokeWidth="1.5"
          />
          <path
            d="m9 9 7 7m0-7-7 7m13 13 7 7m0-7-7 7"
            stroke="#145a69"
            strokeWidth="3"
            strokeLinecap="round"
          />
          <circle
            cx="36"
            cy="13"
            r="4"
            stroke="#ad4f37"
            strokeWidth="2.6"
            fill="none"
          />
        </>
      );
      break;
    case "connect-four":
      art = (
        <>
          <rect
            x="4"
            y="7"
            width="40"
            height="34"
            rx="3"
            fill="#245ea0"
            stroke="#13345c"
            strokeWidth="2"
          />
          {Array.from({ length: 12 }, (_, i) =>
            dot(
              9.5 + (i % 4) * 9.7,
              13 + Math.floor(i / 4) * 10.2,
              3.8,
              [
                "#233955",
                "#29496c",
                "#eeb64d",
                "#e05b4f",
                "#eeb64d",
                "#29496c",
                "#e05b4f",
                "#eeb64d",
                "#e05b4f",
                "#eeb64d",
                "#e05b4f",
                "#eeb64d",
              ][i],
              i,
            ),
          )}
        </>
      );
      break;
    case "backgammon":
      art = (
        <>
          <rect
            x="3"
            y="5"
            width="42"
            height="38"
            rx="4"
            fill="#6c3e2c"
            stroke="#3a231b"
            strokeWidth="2"
          />
          <rect x="6" y="8" width="36" height="32" rx="1" fill="#f6ca92" />
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <path
              key={i}
              d={`M${6 + i * 6} 8h6l-3 13Z M${6 + i * 6} 40h6l-3-13Z`}
              fill={i % 2 ? "#976048" : "#e8ae62"}
            />
          ))}
          <path d="M24 7v34" stroke="#805437" strokeWidth="3" />
          <rect
            x="18"
            y="19"
            width="7"
            height="7"
            rx="1.5"
            fill="#fff1dc"
            stroke="#8e7258"
          />
          {dot(20, 21, 0.7, "#322016")}
          {dot(23, 24, 0.7, "#322016")}
          {dot(9, 11, 3, "#fff1c8")}
          {dot(9, 17, 3, "#fff1c8")}
          {dot(39, 37, 3, "#40281e")}
        </>
      );
      break;
    case "hokm":
      art = (
        <>
          {card(19, 24, -19, "S", "A")}
          {card(29, 23, 14, "H", "K")}
        </>
      );
      break;
    case "haft":
      art = (
        <>
          {card(14, 24, -24, "C", "7")}
          {card(24, 22, 0, "D", "J")}
          {card(33, 24, 23, "H", "7")}
        </>
      );
      break;
    case "poker":
      art = (
        <>
          {card(16, 23, -15, "S", "A")}
          {card(28, 21, 16, "H", "K")}
          <circle
            cx="33"
            cy="34"
            r="9"
            fill="#b73f4e"
            stroke="#fff0c1"
            strokeWidth="2"
            strokeDasharray="4 2"
          />
          <circle
            cx="33"
            cy="34"
            r="5"
            stroke="#fff0c1"
            strokeWidth=".8"
            fill="none"
          />
        </>
      );
      break;
    case "snakes":
      art = (
        <>
          <rect
            x="4"
            y="4"
            width="40"
            height="40"
            rx="5"
            fill="#e4efb6"
            stroke="#558451"
            strokeWidth="2"
          />
          <path
            d="M14 4v40M24 4v40M34 4v40M4 14h40M4 24h40M4 34h40"
            stroke="#8daf77"
            strokeWidth=".75"
          />
          <path
            d="M10 35 33 10m-18 29 23-25M13 31l5 4m3-12 5 4m3-12 5 4"
            stroke="#986438"
            strokeWidth="2.6"
            strokeLinecap="round"
          />
          <path
            d="M12 11c22 1-3 18 15 20s12 10 5 10"
            stroke="#ca4b51"
            strokeWidth="5"
            fill="none"
            strokeLinecap="round"
          />
          <circle cx="12" cy="11" r="3" fill="#ca4b51" />
          <circle cx="11" cy="10" r=".8" fill="#fff" />
        </>
      );
      break;
    case "chess":
      art = (
        <>
          <rect
            x="5"
            y="5"
            width="38"
            height="38"
            rx="5"
            fill="#e7c89e"
            stroke="#8b5937"
            strokeWidth="2"
          />
          {Array.from(
            { length: 16 },
            (_, i) =>
              (i + Math.floor(i / 4)) % 2 === 1 && (
                <rect
                  key={i}
                  x={6 + (i % 4) * 9}
                  y={6 + Math.floor(i / 4) * 9}
                  width="9"
                  height="9"
                  fill="#946947"
                />
              ),
          )}{" "}
          <path
            d="M24 7v11m-5-7h10M15 20l5 3 4-6 4 6 5-3-3 13 5 5H13l5-5Z"
            fill="#fbedd5"
            stroke="#3b2e2f"
            strokeWidth="2"
            strokeLinejoin="round"
          />
        </>
      );
      break;
    case "checkers":
      art = (
        <>
          <rect
            x="5"
            y="5"
            width="38"
            height="38"
            rx="5"
            fill="#f0c99a"
            stroke="#805034"
            strokeWidth="2"
          />
          {Array.from(
            { length: 16 },
            (_, i) =>
              (i + Math.floor(i / 4)) % 2 === 1 && (
                <rect
                  key={i}
                  x={6 + (i % 4) * 9}
                  y={6 + Math.floor(i / 4) * 9}
                  width="9"
                  height="9"
                  fill="#7e4442"
                />
              ),
          )}{" "}
          {dot(19, 19, 7, "#b84943")}
          {dot(32, 32, 7, "#f3d9ac")}
          <circle cx="19" cy="18" r="4.6" fill="none" stroke="#edb19b" />
          <circle cx="32" cy="31" r="4.6" fill="none" stroke="#b78356" />
        </>
      );
      break;
    case "battleship":
      art = (
        <>
          <rect
            x="4"
            y="4"
            width="40"
            height="40"
            rx="5"
            fill="#245879"
            stroke="#18384d"
            strokeWidth="2"
          />
          <path
            d="M14 5v38M24 5v38M34 5v38M5 14h38M5 24h38M5 34h38"
            stroke="#72b0c1"
            strokeWidth=".6"
          />
          <path d="M8 28h32l-7 8H15Z" fill="#ccd7d7" stroke="#243940" />
          <path
            d="M18 28v-8h14v8m-8-8v-5"
            fill="#b3c2c6"
            stroke="#243940"
            strokeWidth="2"
          />
          <circle
            cx="36"
            cy="11"
            r="4.5"
            stroke="#e86c55"
            strokeDasharray="2 1"
            fill="none"
          />
        </>
      );
      break;
    case "dots":
      art = (
        <>
          <rect x="4" y="4" width="40" height="40" rx="5" fill="#e9f1e7" />
          <rect x="10" y="10" width="14" height="14" fill="#97cfb5" />
          <path
            d="M10 10h14v14H10Zm14 14h14v14M24 10h14"
            stroke="#237d6b"
            strokeWidth="3"
            strokeLinecap="round"
            fill="none"
          />
          {Array.from({ length: 9 }, (_, i) =>
            dot(
              10 + (i % 3) * 14,
              10 + Math.floor(i / 3) * 14,
              2,
              "#204e57",
              i,
            ),
          )}
        </>
      );
      break;
    case "ludo":
      art = (
        <>
          <rect
            x="4"
            y="4"
            width="40"
            height="40"
            rx="5"
            fill="#fff1d2"
            stroke="#936546"
          />
          <rect x="6" y="6" width="14" height="14" rx="3" fill="#d65954" />
          <rect x="28" y="6" width="14" height="14" rx="3" fill="#41a87f" />
          <rect x="6" y="28" width="14" height="14" rx="3" fill="#eabd51" />
          <rect x="28" y="28" width="14" height="14" rx="3" fill="#517cca" />
          <path d="m24 20 4 4-4 4-4-4Z" fill="#7b6377" />
          {dot(13, 13, 4, "#a72f3c")}
          {dot(35, 13, 4, "#21735c")}
          {dot(13, 35, 4, "#c08824")}
          {dot(35, 35, 4, "#2c53a0")}
        </>
      );
      break;
    case "dominoes":
      art = (
        <>
          <g transform="translate(19 25) rotate(-23)">
            <rect
              x="-8"
              y="-16"
              width="16"
              height="32"
              rx="3"
              fill="#f5e2bd"
              stroke="#8e765a"
            />
            <path d="M-7 0H7" stroke="#6e5c4c" />
            {[-4, 4].flatMap((x) =>
              [-10, -5].map((y) => dot(x, y, 1.8, "#393139", x * 100 + y)),
            )}
            {dot(-4, 7, 1.9, "#393139")}
            {dot(4, 12, 1.9, "#393139")}
          </g>
          <g transform="translate(31 23) rotate(28)">
            <rect
              x="-7"
              y="-15"
              width="14"
              height="30"
              rx="3"
              fill="#fff4d8"
              stroke="#8e765a"
            />
            <path d="M-6 0H6" stroke="#6e5c4c" />
            {dot(0, -7, 2, "#2a2a3a")}
            {dot(-3, 6, 1.7, "#2a2a3a")}
            {dot(3, 10, 1.7, "#2a2a3a")}
          </g>
        </>
      );
      break;
    case "mafia":
      art = (
        <>
          <circle cx="24" cy="24" r="19" fill="#32273f" />
          <path
            d="M7 21q6-11 17 0 11-11 17 0l-4 12-9 2-4-6-4 6-9-2Z"
            fill="#7c435b"
            stroke="#e8b5a8"
            strokeWidth="1.5"
          />
          <path
            d="M12 24q6-4 10 4-7 5-10-4m24 0q-6-4-10 4 7 5 10-4"
            fill="#f5e3c2"
          />
        </>
      );
      break;
    case "pictionary":
      art = (
        <>
          <rect
            x="5"
            y="7"
            width="38"
            height="34"
            rx="5"
            fill="#fff2d6"
            stroke="#9e7251"
            strokeWidth="2"
          />
          <path
            d="M9 31q9-22 17-8t12 4"
            stroke="#578cc0"
            strokeWidth="3"
            fill="none"
            strokeLinecap="round"
          />
          <path
            d="m14 32 4-11L36 5l7 7-18 18Z"
            fill="#e8a84e"
            stroke="#855d3c"
            strokeWidth="1.5"
          />
          <path d="m14 32 4-11 7 9Z" fill="#39333a" />
          <path d="m32 9 7 7" stroke="#fff0b5" strokeWidth="2" />
        </>
      );
      break;
    case "quiz":
      art = (
        <>
          <circle
            cx="24"
            cy="24"
            r="19"
            fill="#d5a2e8"
            stroke="#704591"
            strokeWidth="2"
          />
          <path
            d="M17 16q2-9 12-5 8 3 4 10-3 5-9 6v3"
            fill="none"
            stroke="#443063"
            strokeWidth="5"
            strokeLinecap="round"
          />
          {dot(24, 36, 2.7, "#443063")}
        </>
      );
      break;
    default:
      art = (
        <>
          <rect
            x="5"
            y="7"
            width="21"
            height="27"
            rx="4"
            transform="rotate(-8 15 20)"
            fill="#f6c68b"
            stroke="#9a653a"
          />
          <rect
            x="22"
            y="15"
            width="21"
            height="27"
            rx="4"
            transform="rotate(7 32 28)"
            fill="#b6cba3"
            stroke="#60835e"
          />
          <text
            x="15"
            y="25"
            fontSize="15"
            fontWeight="800"
            fill="#744527"
            textAnchor="middle"
          >
            A
          </text>
          <text
            x="32"
            y="34"
            fontSize="15"
            fontWeight="800"
            fill="#335d43"
            textAnchor="middle"
          >
            ب
          </text>
        </>
      );
  }
  return (
    <svg
      className="game-mini-art"
      viewBox="0 0 48 48"
      aria-hidden="true"
      focusable="false"
    >
      {art}
    </svg>
  );
}

/** Original raised X/O tokens, rendered with layered highlights. */
export function TicToken({ seat }: { seat: number }) {
  const cross = seat === 0;
  const path = "M19 19L45 45M45 19L19 45";
  return (
    <svg viewBox="0 0 64 64" className="tic-physical-token" aria-hidden="true">
      <g
        transform="translate(0 3)"
        stroke="#513827"
        strokeWidth="11"
        fill="none"
        strokeLinecap="round"
      >
        {cross ? <path d={path} /> : <circle cx="32" cy="32" r="18" />}
      </g>
      <g
        stroke={cross ? "#216d80" : "#b65b42"}
        strokeWidth="10"
        fill="none"
        strokeLinecap="round"
      >
        {cross ? <path d={path} /> : <circle cx="32" cy="32" r="18" />}
      </g>
      <g
        transform="translate(-1 -2)"
        stroke={cross ? "#83ccce" : "#efb081"}
        strokeOpacity=".8"
        strokeWidth="2"
        fill="none"
        strokeLinecap="round"
      >
        {cross ? <path d={path} /> : <circle cx="32" cy="32" r="18" />}
      </g>
    </svg>
  );
}

/** The visible artwork remains circular even when the responsive hit area is narrower. */
export function ConnectCellArt({ seat }: { seat: number }) {
  const gradient = useId();
  const empty = seat < 0;
  const colors = empty
    ? ["#09172e", "#173e64", "#476b9a"]
    : seat === 0
      ? ["#fff4af", "#eab13a", "#b06a15"]
      : ["#ffad94", "#d84543", "#92232f"];
  return (
    <svg
      className={empty ? "connect-hole-art" : "connect-disc-art"}
      viewBox="0 0 64 64"
      preserveAspectRatio="xMidYMid meet"
      aria-hidden="true"
    >
      <defs>
        <radialGradient id={gradient} cx="34%" cy="28%" r="74%">
          <stop offset="0" stopColor={colors[0]} />
          <stop offset=".68" stopColor={colors[1]} />
          <stop offset="1" stopColor={colors[2]} />
        </radialGradient>
      </defs>
      <circle
        className={empty ? "hole-solid" : "disc-solid"}
        cx="32"
        cy="32"
        r="29"
        fill={`url(#${gradient})`}
        stroke={empty ? "#7695b7" : "#0006"}
        strokeWidth="1.5"
      />
      {!empty && (
        <>
          <circle
            cx="32"
            cy="32"
            r="22.5"
            fill="none"
            stroke="#fff5"
            strokeWidth="2"
          />
          <path
            d="M14 24a21 21 0 0 1 17-11"
            fill="none"
            stroke="#fff8"
            strokeLinecap="round"
            strokeWidth="3"
          />
        </>
      )}
    </svg>
  );
}
