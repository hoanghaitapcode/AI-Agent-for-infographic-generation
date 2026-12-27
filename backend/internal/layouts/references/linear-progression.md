---
{
  "order": 2,
  "id": "linear-progression",
  "vi": "Quy trình tuần tự",
  "en": "Linear progression",
  "instruction": "Xếp các bước theo thứ tự trên một trục, đánh số và nối các bước liên tiếp bằng mũi tên.",
  "planner": {
    "structures": "sequence timeline",
    "kinds": "process",
    "shape": "path",
    "min": 1,
    "max": 7,
    "characters": 850,
    "hero": false,
    "compatibility": {
      "corporate-memphis": "excellent",
      "hand-drawn-edu": "excellent",
      "claymation": "excellent"
    }
  },
  "variants": {
    "timeline": {
      "vi": "Dòng thời gian",
      "instruction": "Xếp các mốc theo thời gian trên một trục, ghi ngày cạnh từng sự kiện.",
      "rules": {
        "Numbered steps or date markers": "Date markers",
        "Icons representing each step/event": "Icons representing each event",
        "Step/event titles at each node": "Event titles at each node",
        "Dates or numbers clearly visible": "Dates clearly visible"
      }
    },
    "process": {
      "vi": "Các bước thực hiện",
      "instruction": "Đánh số các bước, nối theo thứ tự bằng mũi tên, mỗi bước có biểu tượng hành động.",
      "rules": {
        "Numbered steps or date markers": "Numbered steps",
        "Icons representing each step/event": "Icons representing each step",
        "Step/event titles at each node": "Step titles at each node",
        "Dates or numbers clearly visible": "Step numbers clearly visible"
      }
    }
  }
}
---
# linear-progression

Sequential progression showing steps, timeline, or chronological events.

## Structure

- Linear arrangement (horizontal or vertical)
- Nodes/markers at key points
- Connecting line or path between nodes
- Clear start and end points
- Directional flow indicators

## Variants

| Variant | Focus | Visual Emphasis |
|---------|-------|-----------------|
| **Timeline** | Chronological events, dates | Time markers, period labels |
| **Process** | Action steps, numbered sequence | Step numbers, action icons |

## Best For

- Step-by-step tutorials and how-tos
- Historical timelines and evolution
- Project milestones and roadmaps
- Workflow documentation
- Onboarding processes

## Visual Elements

- Numbered steps or date markers
- Arrows or connectors showing direction
- Icons representing each step/event
- Consistent node spacing
- Progress indicators optional

## Text Placement

- Title at top
- Step/event titles at each node
- Brief descriptions below nodes
- Dates or numbers clearly visible

## Guided Structure

Title above a single continuous track with a clear beginning and end. Align stage headings to their markers. Use a consistent marker shape and connector weight.

## Guided Adaptation

Run left to right on wide canvases and top to bottom on narrow ones. Space milestones by copy length. Use one marker per item for a single group of steps.

## Recommended Pairings

- `craft-handmade`: Friendly tutorials and timelines
- `ikea-manual`: Clean assembly instructions
- `corporate-memphis`: Business process flows
- `aged-academia`: Historical discoveries
