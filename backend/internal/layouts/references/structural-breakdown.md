---
{
  "order": 10,
  "id": "structural-breakdown",
  "vi": "Phân rã cấu trúc",
  "en": "Structural breakdown",
  "instruction": "Minh họa từng bộ phận của tổng thể bằng hình tách lớp và đường dẫn nhãn.",
  "planner": {
    "structures": "components spatial",
    "kinds": "list definition",
    "shape": "map",
    "min": 1,
    "max": 6,
    "characters": 620,
    "hero": true
  },
  "variants": {
    "exploded": {
      "vi": "Tách rời bộ phận",
      "instruction": "Tách các bộ phận ra quanh vật thể, nối nhãn và thể hiện vị trí lắp ghép.",
      "rules": {
        "Exploded or cutaway view": "Exploded view"
      }
    },
    "cross-section": {
      "vi": "Mặt cắt",
      "instruction": "Vẽ mặt cắt qua vật thể, ghi nhãn các lớp và thành phần bên trong.",
      "rules": {
        "Exploded or cutaway view": "Cutaway view"
      }
    }
  }
}
---
# structural-breakdown

Internal structure visualization with labeled parts or layers.

## Structure

- Central subject (object, system, body)
- Parts or layers clearly shown
- Labels with callout lines
- Exploded or cutaway view
- Optional zoomed detail sections

## Variants

| Variant | View Type | Visual Emphasis |
|---------|-----------|-----------------|
| **Exploded** | Parts separated outward | Component relationships |
| **Cross-section** | Sliced/cutaway view | Internal layers, composition |

## Best For

- Product part breakdowns
- Anatomy explanations
- System components
- Device teardowns
- Material composition

## Visual Elements

- Main subject clearly rendered
- Callout lines with dots/arrows
- Label boxes at endpoints
- Numbered parts optionally
- Layer boundaries or separation

## Text Placement

- Title at top
- Part/layer labels at callouts
- Brief descriptions in boxes
- Legend for numbered systems
- Depth/thickness if relevant

## Guided Structure

Use an integrated cutaway or system diagram with clear anchors for individual parts. For abstract systems show functional modules, not anatomical or mechanical parts. Anchor each caption to its corresponding component.

## Guided Adaptation

Keep any ordered transaction in its own strip. Use leader lines for identification. Only draw directional connections supported by the copy.

## Recommended Pairings

- `technical-schematic`: Technical schematics
- `aged-academia`: Classic anatomical style
- `craft-handmade`: Friendly breakdowns
