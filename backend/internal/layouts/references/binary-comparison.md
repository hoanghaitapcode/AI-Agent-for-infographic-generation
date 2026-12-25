---
{
  "order": 4,
  "id": "binary-comparison",
  "vi": "So sánh hai bên",
  "en": "Side-by-side comparison",
  "instruction": "Chia hai cột cân đối, đặt mỗi đối tượng một bên và căn các tiêu chí tương ứng cùng hàng.",
  "planner": {
    "structures": "comparison",
    "kinds": "comparison",
    "shape": "columns",
    "min": 1,
    "max": 2,
    "characters": 720,
    "hero": false,
    "compatibility": {
      "subway-map": "weak"
    }
  },
  "variants": {
    "before-after": {
      "vi": "Trước và sau",
      "instruction": "Chia đôi, bên trái là trước, bên phải là sau, dùng mũi tên thể hiện thay đổi.",
      "rules": {
        "Left side: Item A / Before / Pro": "Left side: Before",
        "Right side: Item B / After / Con": "Right side: After",
        "Side labels (A/B, Before/After)": "Side labels (Before/After)",
        "VS symbol or divider decoration": "Divider decoration"
      }
    },
    "a-vs-b": {
      "vi": "A và B",
      "instruction": "Đặt A bên trái, B bên phải, căn các tiêu chí tương ứng cùng hàng.",
      "rules": {
        "Left side: Item A / Before / Pro": "Left side: Item A",
        "Right side: Item B / After / Con": "Right side: Item B",
        "Side labels (A/B, Before/After)": "Side labels (A/B)",
        "Transformation arrow for before-after": ""
      }
    },
    "pro-con": {
      "vi": "Ưu và nhược điểm",
      "instruction": "Chia hai cột cân đối, ưu điểm bên trái, nhược điểm bên phải, dùng dấu cộng và trừ.",
      "rules": {
        "Left side: Item A / Before / Pro": "Left side: Pro",
        "Right side: Item B / After / Con": "Right side: Con",
        "Side labels (A/B, Before/After)": "Side labels (Pros/Cons)",
        "VS symbol or divider decoration": "Divider decoration",
        "Transformation arrow for before-after": ""
      }
    }
  }
}
---
# binary-comparison

Side-by-side comparison of two items, states, or concepts.

## Structure

- Vertical divider splitting image in half
- Left side: Item A / Before / Pro
- Right side: Item B / After / Con
- Mirrored layout for easy comparison
- Clear visual distinction between sides

## Variants

| Variant | Focus | Visual Emphasis |
|---------|-------|-----------------|
| **Before-After** | Transformation over time | Temporal change, improvement |
| **A vs B** | Feature comparison | Direct contrast, differences |
| **Pro-Con** | Advantages/disadvantages | Balanced evaluation |

## Best For

- Before/after transformations
- Product or option comparisons
- Pros and cons analysis
- Old vs new comparisons
- Two perspectives on a topic

## Visual Elements

- Strong vertical dividing line or gradient
- Contrasting colors per side
- Matching element positions for comparison
- VS symbol or divider decoration
- Transformation arrow for before-after

## Text Placement

- Main title centered at top
- Side labels (A/B, Before/After)
- Corresponding points aligned horizontally
- Summary at bottom if needed

## Guided Structure

Two equally weighted alternatives with corresponding attributes aligned across the divide. For one group containing both alternatives, place each alternative on one side.

## Guided Adaptation

Use matching row heights and consistent type. Allow wrapping for the longer side without breaking the correspondence.

## Recommended Pairings

- `corporate-memphis`: Business comparisons
- `bold-graphic`: High-contrast dramatic comparisons
- `craft-handmade`: Friendly explainers
