import { copyFileSync, mkdirSync } from "node:fs";
const source = new URL(
  "../../docs/infocraft-team/design-system/",
  import.meta.url,
);
const destination = new URL(
  "../src/components/infocraft/theme/",
  import.meta.url,
);
mkdirSync(new URL("fonts/", destination), { recursive: true });
for (const name of [
  "components.css",
  "tokens.css",
  "fonts/400.ttf",
  "fonts/600.ttf",
  "fonts/Italic.ttf",
  "fonts/OFL.txt",
  "fonts/News-OFL.txt",
]) {
  copyFileSync(new URL(name, source), new URL(name, destination));
}
