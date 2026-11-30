// The start page artwork and the logo mark. A calm router wearing a small
// crown, signal arcs rising from it, and a few devices on an orbit around
// it. Fixed strings we wrote, so building them from markup is safe.
const artSVG = `
<svg viewBox="0 0 360 260" role="img" aria-label="A router with a crown, sending a signal to devices around it" class="art">
  <defs>
    <linearGradient id="art-grad" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#a78bfa"/>
      <stop offset="0.55" stop-color="#f472b6"/>
      <stop offset="1" stop-color="#fb923c"/>
    </linearGradient>
    <linearGradient id="art-body" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#2a2340"/>
      <stop offset="1" stop-color="#1b1629"/>
    </linearGradient>
    <radialGradient id="art-halo" cx="0.5" cy="0.5" r="0.5">
      <stop offset="0" stop-color="#8b5cf6" stop-opacity="0.35"/>
      <stop offset="1" stop-color="#8b5cf6" stop-opacity="0"/>
    </radialGradient>
  </defs>

  <circle cx="180" cy="150" r="120" fill="url(#art-halo)"/>
  <ellipse cx="180" cy="160" rx="150" ry="52" class="art-orbit"/>

  <g class="art-arcs" fill="none" stroke="url(#art-grad)" stroke-linecap="round">
    <path d="M156 98 A34 34 0 0 1 204 98" stroke-width="5" class="a1"/>
    <path d="M140 82 A56 56 0 0 1 220 82" stroke-width="5" class="a2"/>
    <path d="M124 66 A78 78 0 0 1 236 66" stroke-width="5" class="a3"/>
  </g>

  <path d="M163 122 L167 106 L175 114 L180 102 L185 114 L193 106 L197 122 Z" fill="url(#art-grad)"/>

  <line x1="138" y1="150" x2="130" y2="124" class="art-antenna"/>
  <line x1="222" y1="150" x2="230" y2="124" class="art-antenna"/>
  <rect x="112" y="140" width="136" height="44" rx="14" fill="url(#art-body)" stroke="url(#art-grad)" stroke-width="2"/>
  <circle cx="134" cy="162" r="4" class="art-led"/>
  <circle cx="150" cy="162" r="4" class="art-led l2"/>
  <circle cx="166" cy="162" r="4" class="art-led l3"/>
  <rect x="190" y="159" width="40" height="6" rx="3" class="art-vent"/>

  <g class="art-node" transform="translate(34 150)">
    <circle r="17"/>
    <rect x="-6" y="-10" width="12" height="20" rx="3" class="glyph"/>
  </g>
  <g class="art-node" transform="translate(84 206)">
    <circle r="17"/>
    <rect x="-9" y="-6" width="18" height="11" rx="2" class="glyph"/>
    <path d="M-11 8 H11" class="glyph-line"/>
  </g>
  <g class="art-node" transform="translate(278 206)">
    <circle r="17"/>
    <rect x="-10" y="-7" width="20" height="13" rx="2" class="glyph"/>
    <path d="M-4 10 H4" class="glyph-line"/>
  </g>
  <g class="art-node" transform="translate(326 150)">
    <circle r="17"/>
    <rect x="-9" y="-5" width="18" height="10" rx="5" class="glyph"/>
  </g>
</svg>`;

const markSVG = `
<svg viewBox="0 0 32 32" class="mark" aria-hidden="true">
  <defs>
    <linearGradient id="mark-grad" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#a78bfa"/>
      <stop offset="0.55" stop-color="#f472b6"/>
      <stop offset="1" stop-color="#fb923c"/>
    </linearGradient>
  </defs>
  <rect width="32" height="32" rx="9" fill="url(#mark-grad)"/>
  <path d="M9.5 13 A9 9 0 0 1 22.5 13" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" opacity="0.7"/>
  <path d="M10 24 L11 17 L14 20 L16 15.5 L18 20 L21 17 L22 24 Z" fill="#fff"/>
</svg>`;

function parse(markup) {
  const t = document.createElement("template");
  t.innerHTML = markup.trim();
  return t.content.firstChild;
}

export function art() {
  return parse(artSVG);
}

export function mark() {
  return parse(markSVG);
}
