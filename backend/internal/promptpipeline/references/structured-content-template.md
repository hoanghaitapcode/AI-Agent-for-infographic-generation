# Structure the content before selecting a visual treatment

In structuredContent, use the output language for title, heading, textLabels
and dialogues. Put explicit visual directions (colors, mood, arrangement) in
designInstructions as exact prompt excerpts, not on-image copy or facts.
For a topic alone, return an empty designInstructions array. Never add a
suggested palette or layout here. Put suggestions in recommendations only.
If the source states only a topic, use empty preservedFacts arrays rather
than guessing facts, dates or quantities about it.

Give each section a unique stable id. Organize sections around the viewer's
learning objectives, following the source order when it matters. Distinguish:

- content: the message or event in context, with no new numerical claims.
- visualDescription: what to draw, never text that should be printed.
- heading, textLabels and dialogues: only the exact words to show, without
  invented quotes, decorative UI text, or descriptions of the picture.
- preservedFacts: exact source excerpts relevant to that section. Their union
  must be exactly the analysis preservedFacts set, even in no-text mode.

For a process, show the action and its link to the next step. For comparisons,
keep each value attached to its subject and criterion. For statistics, retain
the unit, context and any stated baseline. In a hierarchy, keep the parent and
level clear. For a story, separate dialogue from scene and character cues.

## textMode

- standard (default): supply a title and at least one heading, label or dialogue
  per section. Avoid repeating the same words in multiple fields.
- minimal: supply a title, optional short headings, at most three short labels
  per section, and no dialogue. Retain context in content and preservedFacts.
- none: only for an explicit request for no visible text. Set title and every
  heading to the empty string, and textLabels and dialogues to empty arrays.
  Keep meaningful visual descriptions. A selected style never disables text.
