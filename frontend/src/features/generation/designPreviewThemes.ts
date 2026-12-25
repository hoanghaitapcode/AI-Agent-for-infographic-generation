type Theme = {
  paper: string;
  ink: string;
  colors: readonly [string, string, string, string];
  texture: "grid" | "dots" | "paper" | "lines";
  finish: "flat" | "raised" | "sketch" | "outline" | "folded" | "pixel" | "route";
  radius: number;
  font?: string;
};

function theme(paper: string, ink: string, colors: Theme["colors"], texture: Theme["texture"], finish: Theme["finish"], radius: number, font?: string): Theme {
  return { paper, ink, colors, texture, finish, radius, font };
}

const mono = "Consolas, monospace";
const serif = "Georgia, serif";

export const previewThemes: Readonly<Record<string, Theme>> = {
  "craft-handmade": theme("#f5ebd9", "#482e28", ["#f9bfaf", "#f7d787", "#c8dcac", "#b9d4e3"], "paper", "raised", 11),
  "technical-schematic": theme("#102641", "#dcf1ff", ["#214f70", "#28396a", "#1c5b62", "#2d4479"], "grid", "outline", 0, mono),
  "storybook-watercolor": theme("#fff8ef", "#383050", ["#ffdeea", "#cec8f3", "#c4e7e4", "#ffe0bd"], "paper", "sketch", 28, serif),
  "chalkboard": theme("#213731", "#fff5d1", ["#3c5d4a", "#574e39", "#48526a", "#574354"], "paper", "sketch", 4),
  "bold-graphic": theme("#ffdf63", "#211827", ["#ffaeba", "#a2d9f7", "#d0e682", "#fff5de"], "dots", "raised", 0),
  "claymation": theme("#f4e9ff", "#372c50", ["#f7a7c3", "#b4c3f8", "#ffe194", "#9ad8c8"], "dots", "raised", 26),
  "hand-drawn-edu": theme("#fffdf2", "#303d59", ["#ffe49a", "#f9c6bb", "#c6e3a5", "#c2dcff"], "lines", "sketch", 9),
  "aged-academia": theme("#ecdbb2", "#4e3423", ["#e9bb91", "#e8ca86", "#c6c18f", "#d6b3a4"], "paper", "outline", 3, serif),
  "origami": theme("#edf5fa", "#202e49", ["#a3d6ea", "#f3c66a", "#f2a58d", "#a8c7a7"], "grid", "folded", 0),
  "morandi-journal": theme("#eee9df", "#373d3b", ["#d7c0b4", "#e0cead", "#b7c9c0", "#c5c4d6"], "lines", "flat", 8, serif),
  "kawaii": theme("#fff4fa", "#4e3251", ["#ffc7df", "#dfcbff", "#b9f0dd", "#fff0a9"], "dots", "flat", 32),
  "lego-brick": theme("#fff1a9", "#27251d", ["#ff857d", "#9dd2ff", "#b6e47c", "#ffd77c"], "dots", "pixel", 6),
  "ui-wireframe": theme("#eff2f6", "#263d5b", ["#fafbff", "#dce6f3", "#d7e3ee", "#e9eff4"], "grid", "outline", 6, mono),
  "pop-laboratory": theme("#eaf8ed", "#203d46", ["#99e7d2", "#dde77c", "#f7b7d5", "#b8c5fa"], "grid", "flat", 16),
  "subway-map": theme("#fff7e9", "#1c423d", ["#bde4ca", "#a8d9ef", "#ffd1a4", "#f4bdb4"], "grid", "route", 25),
  "ikea-manual": theme("#fff", "#193762", ["#deedff", "#ffeb94", "#deedff", "#ffeb94"], "lines", "outline", 1),
  "knolling": theme("#f5f2eb", "#3d3830", ["#ead5cc", "#dde4c7", "#d2dcf0", "#f6e0ad"], "grid", "raised", 5),
  "corporate-memphis": theme("#f1f5ff", "#202b57", ["#b9c8ff", "#fababa", "#ade9db", "#f8dc99"], "dots", "flat", 24),
  "cyberpunk-neon": theme("#180d32", "#b5fff4", ["#432358", "#2b365d", "#343166", "#48224e"], "grid", "outline", 1, mono),
  "pixel-art": theme("#24354f", "#f5f5dc", ["#3b536d", "#625171", "#355d63", "#744a57"], "grid", "pixel", 0, mono),
  "retro-pop-grid": theme("#fbe7b8", "#2b2830", ["#f8a690", "#f4c958", "#b9cb8d", "#8bc6c9"], "grid", "raised", 0),
  "retro-popup-pop": theme("#f9dcca", "#3d2131", ["#ffb7c1", "#d2c3ff", "#ffe175", "#9edbc1"], "dots", "folded", 5),
};
