---
{
  "order": 7,
  "id": "hierarchical-layers",
  "vi": "Phân tầng",
  "en": "Hierarchical layers",
  "instruction": "Xếp các cấp thành tầng, cấp cao nhất ở trên, ghi nhãn từng tầng.",
  "planner": {
    "structures": "hierarchy",
    "kinds": "list definition",
    "shape": "stack",
    "min": 1,
    "max": 6,
    "characters": 570,
    "hero": false,
    "compatibility": {
      "knolling": "weak"
    }
  },
  "variants": {
    "pyramid": {
      "vi": "Kim tự tháp",
      "instruction": "Xếp các tầng thành kim tự tháp thẳng đứng, cấp cao nhất ở đỉnh.",
      "rules": {
        "Core/top: most important/central": "Top: most important",
        "Outer/bottom: decreasing importance": "Bottom: decreasing importance",
        "Decorative apex/center element": "Decorative apex element",
        "Multiple layers from core to periphery": "Multiple layers from apex to base"
      }
    },
    "concentric": {
      "vi": "Vòng đồng tâm",
      "instruction": "Vẽ các vòng đồng tâm, từ lõi ra ngoài theo mức độ ảnh hưởng.",
      "rules": {
        "Core/top: most important/central": "Core: most central",
        "Outer/bottom: decreasing importance": "Outer rings: decreasing importance",
        "Decorative apex/center element": "Decorative center element"
      }
    }
  }
}
---
# hierarchical-layers

Nested layers showing levels of importance, influence, or proximity.

## Structure

- Multiple layers from core to periphery
- Core/top: most important/central
- Outer/bottom: decreasing importance
- 3-7 levels typically
- Clear boundaries between levels

## Variants

| Variant | Shape | Visual Emphasis |
|---------|-------|-----------------|
| **Pyramid** | Triangle, vertical | Top-down hierarchy, quantity |
| **Concentric** | Rings, radial | Center-out influence, proximity |

## Best For

- Maslow's hierarchy style concepts
- Priority and importance levels
- Spheres of influence
- Organizational structures
- Stakeholder analysis

## Visual Elements

- Distinct color per level
- Icons or illustrations per tier
- Size indicates importance/quantity
- Labels inside or beside layers
- Decorative apex/center element

## Text Placement

- Title at top or side
- Level names inside each tier
- Brief descriptions outside
- Quantities or percentages if relevant
- Legend for color meanings

## Guided Structure

Arrange related levels in the supplied hierarchy. Give peer elements equal visual weight and mark each level with a distinct boundary.

## Guided Adaptation

Keep captions horizontal and route longer copy to aligned margins. Avoid adding ranks or implied proportions.

## Recommended Pairings

- `craft-handmade`: Playful layered concepts
- `corporate-memphis`: Business hierarchies
- `technical-schematic`: Technical 3D pyramids
