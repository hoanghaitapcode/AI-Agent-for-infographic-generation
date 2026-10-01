BEGIN;

-- Fixture database only. TV1 creates real users through application auth.
-- This account is disabled and its placeholder hash cannot be used to sign in.
INSERT INTO users (id, email, password_hash, display_name, status)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'seed@infocraft.local',
    'disabled-seed-account-no-login',
    'InfoCraft Seed',
    'disabled'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO projects (id, owner_id, name)
VALUES (
    '00000000-0000-0000-0000-000000000002',
    '00000000-0000-0000-0000-000000000001',
    'Quy trình thực hiện đồ án'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO documents (id, project_id, revision, spec)
VALUES (
    '00000000-0000-0000-0000-000000000003',
    '00000000-0000-0000-0000-000000000002',
    1,
    $document$
    {
      "schemaVersion": 1,
      "documentId": "00000000-0000-0000-0000-000000000003",
      "revision": 1,
      "canvas": {
        "width": 1080,
        "height": 1440,
        "backgroundColor": "#FFFFFF"
      },
      "theme": {
        "fontFamily": "Noto Sans",
        "primaryColor": "#126B5E"
      },
      "elements": [
        {
          "id": "title-01",
          "kind": "text",
          "role": "heading",
          "text": "Quy trình thực hiện đồ án",
          "frame": {
            "x": 80,
            "y": 60,
            "width": 920,
            "height": 100,
            "rotation": 0,
            "opacity": 1
          },
          "style": {
            "fontSize": 32,
            "fontWeight": "600",
            "color": "#1A1A2E",
            "textAlign": "center"
          },
          "locks": {
            "position": false,
            "size": false,
            "content": false
          }
        },
        {
          "id": "panel-01",
          "kind": "shape",
          "shapeType": "rectangle",
          "frame": {
            "x": 80,
            "y": 210,
            "width": 920,
            "height": 420,
            "rotation": 0,
            "opacity": 1
          },
          "style": {
            "fill": "#E8F3F0",
            "stroke": "#126B5E",
            "strokeWidth": 2,
            "cornerRadius": 24
          },
          "locks": {
            "position": false,
            "size": false,
            "content": true
          }
        },
        {
          "id": "illustration-01",
          "kind": "image",
          "assetId": null,
          "frame": {
            "x": 640,
            "y": 240,
            "width": 300,
            "height": 300,
            "rotation": 0,
            "opacity": 1
          },
          "fit": "contain",
          "altText": "Minh họa quy trình thực hiện đồ án",
          "locks": {
            "position": false,
            "size": false,
            "content": false
          }
        }
      ]
    }
    $document$::jsonb
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO document_versions (document_id, revision, spec)
SELECT id, revision, spec
FROM documents
WHERE id = '00000000-0000-0000-0000-000000000003'
ON CONFLICT (document_id, revision) DO NOTHING;

COMMIT;
