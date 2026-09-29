import React, { useState, useEffect, useRef } from 'react';
import { generateImage, getJobStatus, renderInfographic } from '../../../lib/api/analyze';
import { Image as ImageIcon, Send, Loader2, AlertCircle, CheckCircle2, ExternalLink } from 'lucide-react';

export default function PreviewCanvas({ data, templateId, brandKit, type }: any) {
  const [svgContent, setSvgContent] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [prompt, setPrompt] = useState('');
  const [generatedImageUrl, setGeneratedImageUrl] = useState('');
  const [imgLoading, setImgLoading] = useState(false);
  const [statusMessage, setStatusMessage] = useState('');
  const [errorMessage, setErrorMessage] = useState('');
  
  const pollTimerRef = useRef<NodeJS.Timeout | null>(null);

  useEffect(() => {
    return () => {
      if (pollTimerRef.current) {
        clearInterval(pollTimerRef.current);
      }
    };
  }, []);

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

  const resolveAssetUrl = (url: string) => {
    if (!url) return '';
    if (url.startsWith('http://') || url.startsWith('https://')) {
      return url;
    }
    return `http://localhost:18080${url.startsWith('/') ? '' : '/'}${url}`;
  };

  const pollJobStatus = (jobId: string) => {
    let attempts = 0;
    const maxAttempts = 60; // 90 seconds max

    if (pollTimerRef.current) {
      clearInterval(pollTimerRef.current);
    }

    pollTimerRef.current = setInterval(async () => {
      attempts++;
      try {
        const res = await getJobStatus(jobId);
        if (res.status === 'done' && res.assetUrl) {
          if (pollTimerRef.current) clearInterval(pollTimerRef.current);
          setGeneratedImageUrl(resolveAssetUrl(res.assetUrl));
          setStatusMessage('Tạo ảnh từ GPTi2Store thành công!');
          setImgLoading(false);
        } else if (res.status === 'failed') {
          if (pollTimerRef.current) clearInterval(pollTimerRef.current);
          setErrorMessage(res.error || 'Tạo ảnh thất bại từ GPTi2Store');
          setImgLoading(false);
        } else {
          setStatusMessage(`Đang chờ GPTi2Store xử lý... (${attempts * 1.5}s)`);
        }
      } catch (err: any) {
        console.error('Polling error:', err);
      }

      if (attempts >= maxAttempts) {
        if (pollTimerRef.current) clearInterval(pollTimerRef.current);
        setErrorMessage('Hết thời gian chờ (Timeout 90s)');
        setImgLoading(false);
      }
    }, 1500);
  };

  const handleGenerateImage = async () => {
    if (!prompt.trim() || imgLoading) return;

    setImgLoading(true);
    setErrorMessage('');
    setStatusMessage('Server đang chuẩn hóa prompt & gọi API GPTi2.store...');

    try {
      const res = await generateImage(prompt.trim());
      
      if (res.status === 'done' && res.assetUrl) {
        setGeneratedImageUrl(resolveAssetUrl(res.assetUrl));
        setStatusMessage('Tạo ảnh từ GPTi2Store thành công!');
        setImgLoading(false);
        return;
      }

      if (res.status === 'failed' || res.error) {
        setErrorMessage(res.error || 'Không thể tạo ảnh');
        setImgLoading(false);
        return;
      }

      if (res.jobId) {
        pollJobStatus(res.jobId);
      } else {
        setErrorMessage('Không nhận được mã công việc (jobId)');
        setImgLoading(false);
      }
    } catch (err: any) {
      console.error(err);
      setErrorMessage(err.message || 'Lỗi kết nối tới máy chủ');
      setImgLoading(false);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      handleGenerateImage();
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

      <div className="border-t bg-white p-4 flex flex-col gap-3 shadow-md z-10">
        <div className="flex items-center justify-between">
          <h3 className="font-semibold text-sm text-slate-800 flex items-center gap-2">
            <ImageIcon size={16} className="text-emerald-600" />
            Sinh Ảnh Minh Họa Thật (GPTi2.store API)
          </h3>
          <span className="text-xs text-emerald-700 bg-emerald-50 px-2.5 py-0.5 rounded border border-emerald-200 font-medium">
            50đ / ảnh (Quality: Low)
          </span>
        </div>

        <div className="flex gap-2">
          <input 
            type="text" 
            placeholder="Nhập mô tả ảnh (Ví dụ: một chú mèo phi hành gia, màu nước)..."
            className="flex-1 border border-slate-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            onKeyDown={handleKeyDown}
            disabled={imgLoading}
          />
          <button 
            className="bg-emerald-600 text-white px-4 py-2 rounded-lg hover:bg-emerald-700 disabled:opacity-50 transition-colors flex items-center gap-2 font-medium text-sm"
            onClick={handleGenerateImage}
            disabled={imgLoading || !prompt.trim()}
          >
            {imgLoading ? <Loader2 size={16} className="animate-spin" /> : <Send size={16} />}
            Tạo ảnh
          </button>
        </div>

        {imgLoading && (
          <div className="flex items-center gap-2 text-xs text-amber-700 bg-amber-50 p-2 rounded border border-amber-200">
            <Loader2 size={14} className="animate-spin text-amber-600" />
            <span>{statusMessage}</span>
          </div>
        )}

        {errorMessage && (
          <div className="flex items-start gap-2 text-xs text-rose-700 bg-rose-50 p-2.5 rounded border border-rose-200">
            <AlertCircle size={15} className="text-rose-600 shrink-0 mt-0.5" />
            <div className="flex-1">
              <p className="font-semibold">Lỗi tạo ảnh:</p>
              <p className="mt-0.5">{errorMessage}</p>
            </div>
          </div>
        )}

        {generatedImageUrl && !imgLoading && (
          <div className="mt-1 p-2.5 bg-emerald-50 rounded-lg border border-emerald-200 flex items-center justify-between">
            <div className="flex items-center gap-3">
              <img 
                src={generatedImageUrl} 
                alt="Generated from GPTi2Store" 
                className="w-16 h-16 object-cover border border-emerald-300 rounded-md shadow-sm"
              />
              <div>
                <p className="text-xs font-semibold text-emerald-800 flex items-center gap-1">
                  <CheckCircle2 size={14} className="text-emerald-600" />
                  Ảnh đã sinh thành công từ GPTi2.store!
                </p>
                <p className="text-[11px] text-emerald-600 mt-0.5 truncate max-w-xs">
                  {prompt}
                </p>
              </div>
            </div>
            <a 
              href={generatedImageUrl} 
              target="_blank" 
              rel="noopener noreferrer"
              className="text-xs bg-emerald-600 text-white px-3 py-1.5 rounded hover:bg-emerald-700 transition-colors flex items-center gap-1 shrink-0 font-medium"
            >
              Xem đầy đủ <ExternalLink size={12} />
            </a>
          </div>
        )}
      </div>
    </div>
  );
}
