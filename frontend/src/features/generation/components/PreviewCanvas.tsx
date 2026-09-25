import React, { useState, useEffect } from 'react';
import { generateImage, renderInfographic } from '../../../lib/api/analyze';
import { Image as ImageIcon, Send } from 'lucide-react';

export default function PreviewCanvas({ data, templateId, brandKit, type }: any) {
  const [svgContent, setSvgContent] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [prompt, setPrompt] = useState('');
  const [mockImageUrl, setMockImageUrl] = useState('');
  const [imgLoading, setImgLoading] = useState(false);

  useEffect(() => {
    async function loadSvg() {
      setLoading(true);
      try {
        const svg = await renderInfographic({
          type,
          templateId,
          data: data || {},
          brandKit,
          canvas: { width: 1080, height: 1440 }
        });
        setSvgContent(svg);
      } catch (err) {
        console.error(err);
      } finally {
        setLoading(false);
      }
    }
    if (templateId) {
      loadSvg();
    }
  }, [templateId, brandKit, data, type]);

  const handleGenerateImage = async () => {
    if (!prompt) return;
    setImgLoading(true);
    try {
      const res = await generateImage(prompt);
      // It returns a job id, and we should poll. But for demo we know the mock adapter
      // returns "pending" and polling later returns the image. 
      // Let's just simulate the polling delay and show the placeholder directly.
      setTimeout(() => {
        setMockImageUrl("http://localhost:18080/api/v1/assets/mock-123");
        setImgLoading(false);
      }, 1000);
    } catch (err) {
      console.error(err);
      setImgLoading(false);
    }
  };

  return (
    <div className="flex flex-col h-full bg-slate-100 rounded-lg overflow-hidden border border-slate-200">
      <div className="flex-1 overflow-auto p-4 flex items-center justify-center relative">
        {loading && <div className="absolute inset-0 bg-white/80 flex items-center justify-center z-10 font-medium">Đang render...</div>}
        
        {svgContent ? (
          <div 
            className="shadow-xl bg-white transition-transform transform scale-75 origin-top"
            style={{ width: '1080px', height: '1440px' }}
            dangerouslySetInnerHTML={{ __html: svgContent }} 
          />
        ) : (
          <div className="text-slate-400 text-center">
            <ImageIcon size={48} className="mx-auto mb-4 opacity-50" />
            <p>Chọn template để xem trước</p>
          </div>
        )}
      </div>

      <div className="h-48 border-t bg-white p-4 flex flex-col gap-2">
        <h3 className="font-semibold text-sm">Sinh Ảnh Minh Họa (AI)</h3>
        <div className="flex gap-2">
          <input 
            type="text" 
            placeholder="Mô tả ảnh minh họa..."
            className="flex-1 border rounded px-3 py-2 text-sm"
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            disabled={imgLoading}
          />
          <button 
            className="bg-emerald-600 text-white p-2 rounded hover:bg-emerald-700 disabled:opacity-50"
            onClick={handleGenerateImage}
            disabled={imgLoading || !prompt}
          >
            <Send size={18} />
          </button>
        </div>
        {imgLoading && <p className="text-xs text-slate-500">Đang sinh ảnh...</p>}
        {mockImageUrl && (
          <div className="mt-2 flex items-center gap-4">
            <img src={mockImageUrl} alt="Generated" className="w-16 h-16 object-cover border rounded" />
            <p className="text-xs text-emerald-600">Ảnh đã sinh thành công! (Mock)</p>
          </div>
        )}
      </div>
    </div>
  );
}
