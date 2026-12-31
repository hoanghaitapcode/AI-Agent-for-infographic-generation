"""Export CSS tokens and local icon names for the static guide, no build required."""
import json
import re
from pathlib import Path
root = Path(__file__).resolve().parent
tokens = dict(re.findall(r'(--ic-[a-z0-9-]+)\s*:\s*([^;]+);', (root/'tokens.css').read_text()))
icons = {p.stem:p.read_text() for p in sorted((root/'icons').glob('*.svg'))}
assert tokens and icons
(root/'tokens.json').write_text(json.dumps(tokens, indent=2)+'\n')
(root/'data.js').write_text('const tokens = '+json.dumps(tokens)+';\nconst symbols = '+json.dumps(icons)+';\n')
print(len(tokens), 'tokens,',len(icons),'icons')
