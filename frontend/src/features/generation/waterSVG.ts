// Studio v2 water cycle from docs/implementation/content-analysis-prototype.html.
// Each data URL is a standalone SVG, so filters can share stable IDs.
export function waterSVG(L: number, S: number, aspect: string) {
    const uid = "water-", u = (n: string) => "url(#" + uid + n + ")", paper = S === 0, tech = S === 1, ch = S === 2;
    const [bg, ink, accent, sea, leaf, plum, sky, white] = [
        ["#f6eedb", "#253c35", "#eea831", "#26869a", "#526f45", "#85405d", "#acd9da", "#fffbee"],
        ["#153864", "#f2f9ff", "#ffbf52", "#71def4", "#9ce4dd", "#b4ccfb", "#73c8ff", "#f4fcff"],
        ["#172823", "#fffaf0", "#ffe270", "#78c9ff", "#a6e796", "#ff9999", "#8fdcf1", "#fffdf4"]
    ][S];
    const [a, b] = aspect.split(":").map(Number), W = a > b ? 1200 : 900, H = Math.round(W * b / a), wide = W > H, tall = H > 1200;
    const sans = paper ? "Trebuchet MS, Arial, sans-serif" : tech ? "Arial, sans-serif" : "Comic Sans MS, Segoe Print, cursive";
    const line = (d: string, c = ink, w = 3, dash = "") => "<path d=\"" + d + "\" fill=\"none\" stroke=\"" + c + "\" stroke-width=\"" + w + "\" " + (dash ? "stroke-dasharray=\"" + dash + "\"" : "") + "/>";
    const path = (d: string, c: string, w = 3) => paper ? "<path d=\"" + d + "\" fill=\"" + c + "\"/>" : "<path d=\"" + d + "\" fill=\"" + c + "\" fill-opacity=\"" + (ch ? 0.055 : 0.115) + "\" stroke=\"" + c + "\" stroke-width=\"" + w + "\"/>";
    const circle = (x: number, y: number, r: number, c: string, fill = true) => "<circle cx=\"" + x + "\" cy=\"" + y + "\" r=\"" + r + "\" fill=\"" + (fill ? c : "none") + "\" " + (fill ? "" : "stroke=\"" + c + "\" stroke-width=\"3\"") + "/>";
    const text = (x: number, y: number, t: string | number, size: number, c = ink, weight = 700, space = 0, anchor = "middle") => "<text x=\"" + x + "\" y=\"" + y + "\" font-size=\"" + size + "\" fill=\"" + c + "\" font-weight=\"" + weight + "\" letter-spacing=\"" + space + "\" text-anchor=\"" + anchor + "\">" + t + "</text>";
    const group = (x: number, y: number, z: number, inside: string, rot = 0) => "<g transform=\"translate(" + x + " " + y + ") scale(" + z + ") rotate(" + rot + ")\">" + inside + "</g>";
    const repeat = (n: number, f: (index: number) => string) => Array.from({ length: n }, (_, i) => f(i)).join("");
    const shade = (s: string) => paper ? "<g filter=\"" + u("shade") + "\">" + s + "</g>" : s;
    const sun = (x: number, y: number, r: number) => group(x, y, r / 25, repeat(12, i => group(0, 0, 1, line("M0 -32v-9", accent, 4), i * 30)) + circle(0, 0, 25, accent, paper) + (paper ? "" : repeat(7, i => line("M-12 " + (-10 + i * 4) + "l24 -5", accent, 1.6))));
    const cloud = (x: number, y: number, k: number) => group(x, y, k, shade(path("M-51 16 C-72 12 -69 -18 -45 -17 C-33 -55 10 -49 20 -23 C38 -30 51 -18 50 -7 C74 -2 66 19 47 18 Z", white, 3.5)) + (tech ? line("M-46 6h76", sky, 1) : ""));
    const wave = (y: number, c: string) => line("M-76 " + y + " q10 -9 20 0t20 0t20 0t20 0t20 0t20 0t20 0", c, 4);
    const tree = (x: number, y: number, k: number) => group(x, y, k, line("M0 0v-38", paper ? plum : leaf, 4) + path("M-20 -11L-11 -27L-17 -26L1 -64L16 -29L10 -29L22 -13Z", leaf) + (paper ? path("M1 -64L22 -13L2 -12Z", "#305e4d") : ""));
    const hill = (x: number, y: number, k: number) => group(x, y, k, path("M-71 18L-10 -61L4 -67L76 17Z", paper ? "#71937d" : leaf) + path("M4 -67L76 17L22 12Z", paper ? "#396855" : leaf) + path("M-24 -42L-10 -61L4 -67L29 -40L8 -47L3 -36L-6 -49Z", white, 2));
    const arrow = (x: number, y: number, rot: number, k: number, c = sea) => group(x, y, k, line("M0 22V-22 M-9 -12L0 -23L9 -12", c, 4), rot);
    const rain = repeat(5, i => line("M" + (-40 + i * 21) + " " + (i % 2 ? 15 : 7) + "l-9 20", sea, 5));
    function art(i: number) {
        let s = "";
        if (i === 0)
            s = sun(-26, -23, 26) + wave(39, sea) + wave(55, sea) + arrow(17, 0, 0, 0.82, plum) + arrow(49, -16, 0, 1, plum);
        if (i === 1)
            s = sun(35, -28, 20) + cloud(-17, -8, 0.89) + cloud(25, 21, 0.82) + repeat(3, j => circle(j * 25 - 34, 48, 4, sea));
        if (i === 2)
            s = cloud(0, -19, 1.12) + rain + wave(52, sea);
        if (i === 3)
            s = hill(-20, -4, 0.88) + tree(34, 18, 0.98) + tree(58, 20, 0.71) + wave(35, sea) + wave(51, sea);
        if (tech)
            s += line("M43 -30L63 -54H90", accent, 1.8) + circle(43, -30, 3.2, accent) + line("M-85 65H85", sky, 1, "6 7");
        if (ch)
            s += line("M-80 -43h16m-8 -8v16 M69 20h12m-6 -6v12", accent, 3);
        return s;
    }
    function landscape() {
        const lake = path("M-190 44Q-80 19 0 46T190 39L189 103Q50 119 -189 100Z", sea);
        return (paper ? "<ellipse cx=\"0\" cy=\"0\" rx=\"173\" ry=\"119\" fill=\"" + sky + "\"/>" : "") + sun(-84, -54, 34) + cloud(83, -83, 0.83) + group(79, -68, 0.64, rain) + hill(-21, 10, 1.54) + hill(91, 32, 1.1) + shade(path("M-190 44Q-92 -10 -18 25T188 28L189 77H-190Z", paper ? "#91ac58" : leaf)) + lake + shade(path("M-199 41Q-98 27 -27 60L-125 81L-199 76Z", leaf)) + tree(-141, 55, 1.45) + tree(-107, 54, 1.02) + tree(155, 62, 1.45) + tree(127, 67, 0.86) + line("M-95 92h58m17 -18h60m-17 25h58m-98 -42h24", white, 3) + arrow(-172, -26, 0, 1, plum);
    }
    const card = (x: number, y: number, w: number, h: number, i: number) => {
        const d = "M" + (x + 4) + " " + (y + 3) + "l" + (w * 0.57) + " -3 " + (w * 0.43 - 5) + " 3 -2 " + (h * 0.4) + " 2 " + (h * 0.6 - 5) + " -" + (w * 0.64) + " 2 -" + (w * 0.36 - 1) + " -4 2 -" + (h * 0.37) + "Z";
        if (paper)
            return shade(path(d, ["#ffe5a7", "#fefaf0", "#c4e4ea", "#d5e3b9", "#fff8e5"][i]));
        if (tech)
            return "<rect x=\"" + x + "\" y=\"" + y + "\" width=\"" + w + "\" height=\"" + h + "\" fill=\"#173e6c\" stroke=\"" + sky + "\" stroke-width=\"1.6\"/>" + line("M" + x + " " + (y + 18) + "v-18h18M" + (x + w - 18) + " " + (y + h) + "h18v-18", white, 3);
        return "<rect x=\"" + x + "\" y=\"" + y + "\" width=\"" + w + "\" height=\"" + h + "\" rx=\"19\" stroke=\"" + [accent, white, sea, leaf, white][i] + "\" stroke-opacity=\".72\" stroke-width=\"3\" fill=\"" + bg + "\"/>";
    };
    const titles = ["Bay h\u01A1i", "Ng\u01B0ng t\u1EE5", "M\u01B0a", "D\u00F2ng ch\u1EA3y"], sub = ["N\u01B0\u1EDBc th\u00E0nh h\u01A1i", "H\u01A1i t\u1EA1o m\u00E2y", "N\u01B0\u1EDBc r\u01A1i xu\u1ED1ng", "N\u01B0\u1EDBc v\u1EC1 s\u00F4ng, bi\u1EC3n"];
    const tile = (x: number, y: number, w: number, h: number, i: number, side = false) => {
        const z = side ? Math.min(w / 430, h / 151, 1.42) : Math.min(w / 236, h / 240, 1.7), cx = x + w / 2, cy = y + h / 2;
        const content = side ? group(-116, 0, 0.89, art(i)) + text(-15, -6, titles[i], 29, ink, 750, 0, "start") + text(-15, 28, sub[i], 21, ink, 500, 0, "start") : group(0, -39, 1, art(i)) + text(0, 60, titles[i], 29) + text(0, 91, sub[i], 20, ink, 500);
        return card(x, y, w, h, i) + group(cx, cy, z, content);
    };
    let body = "";
    const top = wide ? 126 : tall ? 222 : 150, margin = wide ? 44 : 38, span = W - margin * 2, bottom = H - (tall ? 80 : 48), height = bottom - top, gap = 17;
    if (L === 0) {
        const heroW = wide ? span * 0.4 : span, heroH = wide ? height : height * (tall ? 0.35 : 0.42);
        body += card(margin, top, heroW, heroH, 4) + group(margin + heroW / 2, top + heroH / 2, Math.min(heroW / 435, heroH / 270), landscape());
        if (paper)
            body += group(margin + heroW * 0.23, top, 1, "<path fill=\"#deac4d\" opacity=\".72\" d=\"M-53 -13h106l-4 7 4 7 -5 8 4 6H-53l5 -7 -5 -9 4 -6Z\"/>", -7);
        const x = wide ? margin + heroW + gap : margin, y = wide ? top : top + heroH + gap, w = (W - margin - x - gap) / 2, h = (bottom - y - gap) / 2;
        body += repeat(4, i => tile(x + i % 2 * (w + gap), y + Math.floor(i / 2) * (h + gap), w, h, i, !wide && !tall));
    }
    else if (L === 1) {
        const cx = W / 2, cy = top + height / 2, r = Math.min(span * 0.198, height * 0.267), ww = wide ? span * 0.26 : span * 0.383, hh = Math.min(height * 0.3, ww * 1.04);
        body += repeat(4, i => {
            const x = i === 0 || i === 3 ? margin : W - margin - ww, y = i < 2 ? top : bottom - hh;
            return line("M" + cx + " " + cy + "L" + (x + ww / 2) + " " + (y + hh / 2), paper ? plum : sea, 6, ch ? "12 8" : "") + tile(x, y, ww, hh, i, wide);
        });
        body += shade(circle(cx, cy, r, paper ? "#fffbee" : bg)) + circle(cx, cy, r - 6, paper ? accent : sea, false) + group(cx, cy - r * 0.13, r / 254, landscape()) + text(cx, cy + r * 0.62, "V\u00F2ng tu\u1EA7n ho\u00E0n", r * 0.187, ink);
    }
    else {
        const horiz = wide || (!tall && aspect === "1:1");
        if (horiz) {
            const w = (span - 3 * gap) / 4, y = top + height * 0.32, h = height * 0.65;
            body += group(W / 2, top + height * 0.153, Math.min(height / 920, 1.15), landscape());
            body += repeat(4, i => {
                const x = margin + i * (w + gap), cx = x + w / 2, cy = y + h * 0.535;
                return card(x, y, w, h, i) + group(cx, cy, Math.min(w / 214, h / 320), art(i)) + text(cx, cy + h * 0.263, titles[i], w * 0.125) + text(cx, cy + h * 0.367, sub[i], w * 0.088, ink, 500);
            });
            const yy = y + h * 0.185;
            body += line("M" + (margin + w / 2) + " " + yy + "H" + (W - margin - w / 2), paper ? plum : sea, 4);
            body += repeat(4, i => { const x = margin + w / 2 + i * (w + gap); return circle(x, yy, 27, paper ? plum : accent) + text(x, yy + 9, i + 1, 26, paper ? white : bg) + (i < 3 ? arrow(x + (w + gap) / 2, yy, 90, 0.85, paper ? plum : sea) : ""); });
        }
        else {
            const h = (height - 3 * gap) / 4;
            body += line("M99 " + (top + h / 2) + "v" + (3 * (h + gap)), sea, 6);
            body += repeat(4, i => { const y = top + i * (h + gap), cy = y + h / 2; return circle(99, cy, 37, paper ? plum : accent) + text(99, cy + 12, i + 1, 36, paper ? white : bg) + (i < 3 ? arrow(99, cy + (h + gap) / 2, 180, 1.4) : "") + tile(172, y, W - margin - 172, h, i, true); });
        }
    }
    const title = tech ? "V\u00D2NG TU\u1EA6N HO\u00C0N N\u01AF\u1EDAC" : "V\u00F2ng tu\u1EA7n ho\u00E0n n\u01B0\u1EDBc";
    const header = text(W / 2, top * 0.61, title, tech ? 47 : 60, ink, 800, tech ? 2 : -1) + line("M" + (W / 2 - 95) + " " + (top * 0.77) + "q100 " + (tech ? 0 : 5) + " 190 0", accent, tech ? 3 : 7);
    const grain = "<filter id=\"" + uid + "grain\" x=\"0%\" y=\"0%\" width=\"100%\" height=\"100%\"><feTurbulence type=\"fractalNoise\" baseFrequency=\".61\" numOctaves=\"3\" stitchTiles=\"stitch\"/><feColorMatrix type=\"saturate\" values=\"0\"/></filter>";
    const filters = grain + "<filter id=\"" + uid + "shade\" x=\"-25%\" y=\"-25%\" width=\"150%\" height=\"160%\"><feDropShadow dx=\"1\" dy=\"4\" stdDeviation=\"2.5\" flood-color=\"#543923\" flood-opacity=\".27\"/></filter><filter id=\"" + uid + "rough\" x=\"-4%\" y=\"-4%\" width=\"108%\" height=\"108%\"><feTurbulence type=\"fractalNoise\" baseFrequency=\".21\" numOctaves=\"2\" result=\"grain\"/><feDisplacementMap in=\"SourceGraphic\" in2=\"grain\" scale=\"3.6\" xChannelSelector=\"R\" yChannelSelector=\"G\"/></filter>";
    const grid = "<pattern id=\"" + uid + "grid\" width=\"32\" height=\"32\" patternUnits=\"userSpaceOnUse\"><path d=\"M0 32V0H32\" fill=\"none\" stroke=\"#85cdf9\" stroke-opacity=\".29\" stroke-width=\"1.4\"/></pattern>";
    const edge = tech ? "<rect x=\"14\" y=\"14\" width=\"" + (W - 28) + "\" height=\"" + (H - 28) + "\" stroke=\"" + sky + "\" stroke-width=\"1.6\" fill=\"none\"/>" : "";
    const sweep = ch ? repeat(9, i => line("M20 " + (H * 0.49 + i * 14) + "l" + (W - 40) + " -132", "#ffffff05", 40)) : "";
    return "<svg xmlns=\"http://www.w3.org/2000/svg\" role=\"img\" viewBox=\"0 0 " + W + " " + H + "\" width=\"" + W + "\" height=\"" + H + "\" font-family=\"" + sans + "\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><defs>" + filters + grid + "</defs>" + box(bg) + edge + (tech ? box(u("grid")) : sweep) + "<g " + (ch ? "filter=\"" + u("rough") + "\"" : "") + ">" + header + body + "</g>" + (!tech ? "<rect width=\"100%\" height=\"100%\" opacity=\"" + (ch ? 0.16 : 0.22) + "\" style=\"mix-blend-mode:" + (ch ? "screen" : "multiply") + "\" filter=\"" + u("grain") + "\"/>" : "") + "</svg>";
    function box(fill: string) { return "<rect width=\"100%\" height=\"100%\" fill=\"" + fill + "\"/>"; }
}
