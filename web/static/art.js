// The start page artwork: a small house (the LAN's landlord) wearing a
// crown, sending Wi-Fi to the devices around it. Colors come from CSS
// classes so it follows the light and dark theme.
const svg = `
<svg viewBox="0 0 420 250" role="img" aria-label="A house with a crown sending Wi-Fi to a phone, laptop, TV and game console" class="art">
  <circle cx="210" cy="130" r="112" class="art-glow"/>
  <circle cx="210" cy="130" r="78" class="art-glow strong"/>

  <path d="M120 82 C150 92 160 110 176 124" class="art-link"/>
  <path d="M110 192 C140 186 160 174 176 160" class="art-link"/>
  <path d="M300 84 C272 92 262 110 244 124" class="art-link"/>
  <path d="M312 190 C282 186 262 174 244 160" class="art-link"/>

  <g class="art-waves">
    <path d="M196 54 A20 20 0 0 1 224 54" class="art-wave w1"/>
    <path d="M188 46 A31 31 0 0 1 232 46" class="art-wave w2"/>
    <path d="M180 38 A42 42 0 0 1 240 38" class="art-wave w3"/>
  </g>

  <line x1="210" y1="66" x2="210" y2="86" class="art-stroke"/>
  <circle cx="210" cy="64" r="3.5" class="art-accent-fill"/>

  <path d="M168 128 L210 92 L252 128" class="art-roof"/>
  <rect x="176" y="124" width="68" height="56" rx="4" class="art-house"/>
  <rect x="202" y="150" width="16" height="30" rx="2" class="art-door"/>
  <rect x="184" y="134" width="13" height="12" rx="2" class="art-window"/>
  <rect x="223" y="134" width="13" height="12" rx="2" class="art-window"/>
  <path d="M196 110 L200 100 L206 106 L210 96 L214 106 L220 100 L224 110 Z" class="art-crown"/>

  <g transform="translate(98 58)">
    <rect width="22" height="38" rx="4" class="art-device"/>
    <rect x="3" y="5" width="16" height="25" rx="1.5" class="art-screen"/>
  </g>
  <g transform="translate(70 180)">
    <rect x="6" width="40" height="26" rx="3" class="art-device"/>
    <rect x="10" y="4" width="32" height="18" rx="1.5" class="art-screen"/>
    <path d="M0 28 H52 L48 33 H4 Z" class="art-device"/>
  </g>
  <g transform="translate(298 60)">
    <rect width="50" height="32" rx="3" class="art-device"/>
    <rect x="4" y="4" width="42" height="24" rx="1.5" class="art-screen"/>
    <path d="M18 36 H32" class="art-stroke"/>
  </g>
  <g transform="translate(312 178)">
    <rect width="44" height="24" rx="12" class="art-device"/>
    <circle cx="12" cy="12" r="3.5" class="art-accent-fill"/>
    <circle cx="32" cy="10" r="2" class="art-screen"/>
    <circle cx="36" cy="14" r="2" class="art-screen"/>
  </g>
</svg>`;

export function art() {
  // A fixed string we wrote, not data, so parsing it as markup is safe.
  const t = document.createElement("template");
  t.innerHTML = svg.trim();
  return t.content.firstChild;
}
