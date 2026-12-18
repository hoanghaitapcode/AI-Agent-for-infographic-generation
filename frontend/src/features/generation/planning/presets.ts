// The direction picker and both poster renderers share the same palette swatches.
export const directionColors = {
  green: "#4d8f68",
  blue: "#5086b6",
  warm: "#c78950",
  grayscale: "#7c8189",
} as const;
export const directionStyles = ["minimal", "friendly", "editorial"] as const;
export const directionPalettes = Object.keys(directionColors) as (keyof typeof directionColors)[];
