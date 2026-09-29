"use client";

import React, { useState, useRef } from 'react';
import { generateImage, getJobStatus } from '@/lib/api/analyze';
import { 
  Sparkles, 
  Send, 
  Loader2, 
  AlertCircle, 
  Download, 
  ExternalLink, 
  Copy, 
  Check, 
  Image as ImageIcon,
  Palette,
  LayoutGrid,
  FileText,
  Cloud
} from 'lucide-react';

const TEMPLATES = [
  { id: 'process-01', name: 'Quy Trình 4 Bước', category: 'Process', desc: 'Phù hợp trình bày các bước hướng dẫn, quy trình từng mảng' },
  { id: 'comparison-01', name: 'So Sánh Bối Cảnh', category: 'Comparison', desc: 'Đối chiếu 2 phương án, sản phẩm hoặc phương pháp' },
  { id: 'statistics-01', name: 'Thống Kê Số Liệu', category: 'Statistics', desc: 'Tập trung biểu diễn tỉ lệ %, biểu đồ và con số ấn tượng' },
  { id: 'timeline-01', name: 'Dòng Thời Gian', category: 'Timeline', desc: 'Diễn biến lịch sử, lộ trình phát triển theo năm tháng' },
  { id: 'hierarchy-01', name: 'Sơ Đồ Phân Cấp', category: 'Hierarchy', desc: 'Mô tả cấu trúc tổ chức, hệ thống thành phần' },
];

const BRAND_KITS = [
  { id: 'bk1', name: 'Modern Emerald', primaryColor: '#126B5E', font: 'Noto Sans' },
  { id: 'bk2', name: 'Tech Blue', primaryColor: '#2563EB', font: 'Inter' },
  { id: 'bk3', name: 'Warm Orange', primaryColor: '#F97316', font: 'Roboto' },
  { id: 'bk4', name: 'Royal Purple', primaryColor: '#7C3AED', font: 'Outfit' },
];

export default function StreamlinedPage() {
  const [prompt, setPrompt] = useState('sinh ảnh infographic về các cách giải bài tập hàm ẩn toán 12');
  const [selectedTemplate, setSelectedTemplate] = useState('process-01');
  const [selectedBrandKit, setSelectedBrandKit] = useState(BRAND_KITS[0]);
  
  const [imgLoading, setImgLoading] = useState(false);
  const [statusMessage, setStatusMessage] = useState('');
  const [errorMessage, setErrorMessage] = useState('');
  const [generatedImageUrl, setGeneratedImageUrl] = useState('');
  const [copied, setCopied] = useState(false);

  const pollTimerRef = useRef<NodeJS.Timeout | null>(null);

  const resolveAssetUrl = (url: string) => {
    if (!url) return '';
    if (url.startsWith('http://') || url.startsWith('https://')) {
      return url;
    }
    return `http://localhost:18080${url.startsWith('/') ? '' : '/'}${url}`;
  };

  const pollJobStatus = (jobId: string) => {
    if (!jobId) {
      setErrorMessage('Không nhận được mã công việc hợp lệ từ server');
      setImgLoading(false);
      return;
    }

    let attempts = 0;
    const maxAttempts = 120; // 180 seconds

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
          setStatusMessage('Tạo ảnh AI thành công!');
          setImgLoading(false);
        } else if (res.status === 'failed') {
          if (pollTimerRef.current) clearInterval(pollTimerRef.current);
          setErrorMessage(res.error || 'Tạo ảnh thất bại từ GPTi2Store');
          setImgLoading(false);
        } else {
          setStatusMessage(`GPTi2Store đang dựng hình ảnh AI... (${Math.round(attempts * 1.5)}s)`);
        }
      } catch (err: any) {
        console.error('Polling error:', err);
        if (pollTimerRef.current) clearInterval(pollTimerRef.current);
        setErrorMessage(err.message || 'Lỗi khi kiểm tra tiến trình công việc');
        setImgLoading(false);
      }

      if (attempts >= maxAttempts) {
        if (pollTimerRef.current) clearInterval(pollTimerRef.current);
        setErrorMessage('Hết thời gian chờ (Timeout 180s). Vui lòng kiểm tra lại.');
        setImgLoading(false);
      }
    }, 1500);
  };

  const handleGenerateImage = async () => {
    if (!prompt.trim() || imgLoading) return;

    // Tổng hợp prompt chi tiết gồm mô tả + mẫu thiết kế + bảng màu
    const tmplObj = TEMPLATES.find(t => t.id === selectedTemplate);
    const fullPrompt = `Tạo ảnh infographic chuyên nghiệp, dạng ${tmplObj?.name || 'Quy trình'}, màu chủ đạo ${selectedBrandKit.primaryColor}. Nội dung: ${prompt.trim()}`;

    setImgLoading(true);
    setErrorMessage('');
    setGeneratedImageUrl('');
    setStatusMessage('Server đang chuẩn hóa prompt & gửi yêu cầu tạo ảnh đến GPTi2.store...');

    try {
      const res = await generateImage(fullPrompt);
      
      if (res.status === 'done' && res.assetUrl) {
        setGeneratedImageUrl(resolveAssetUrl(res.assetUrl));
        setStatusMessage('Tạo ảnh AI thành công!');
        setImgLoading(false);
        return;
      }

      if (res.status === 'failed' || res.error) {
        setErrorMessage(res.error || 'Không thể tạo ảnh từ server');
        setImgLoading(false);
        return;
      }

      if (res.jobId) {
        pollJobStatus(res.jobId);
      } else {
        setErrorMessage('Không nhận được mã jobId từ server');
        setImgLoading(false);
      }
    } catch (err: any) {
      console.error(err);
      setErrorMessage(err.message || 'Lỗi kết nối tới server backend');
      setImgLoading(false);
    }
  };

  const copyToClipboard = () => {
    if (!generatedImageUrl) return;
    navigator.clipboard.writeText(generatedImageUrl);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <main className="min-h-screen flex flex-col bg-slate-900 text-slate-100 font-sans">
      {/* Top Header */}
      <header className="bg-slate-950 border-b border-slate-800 px-8 py-4 flex items-center justify-between shadow-lg z-20">
        <div className="flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-gradient-to-tr from-emerald-500 to-teal-400 flex items-center justify-center shadow-lg shadow-emerald-500/20">
            <Sparkles className="w-5 h-5 text-slate-950 stroke-[2.5]" />
          </div>
          <div>
            <h1 className="text-xl font-bold tracking-tight text-white flex items-center gap-2">
              InfoCraft <span className="text-emerald-400">AI</span>
            </h1>
            <p className="text-xs text-slate-400">Trực quan hóa Infographic bằng AI (GPTi2.store & Cloudinary)</p>
          </div>
        </div>

        <div className="flex items-center gap-3">
          <span className="text-xs bg-emerald-950/80 text-emerald-400 border border-emerald-800/80 px-3 py-1.5 rounded-full font-medium flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse"></span>
            50đ / Ảnh (GPTi2.store)
          </span>
          <span className="text-xs bg-sky-950/80 text-sky-400 border border-sky-800/80 px-3 py-1.5 rounded-full font-medium flex items-center gap-1.5">
            <Cloud className="w-3.5 h-3.5" />
            Cloudinary Ready
          </span>
        </div>
      </header>

      {/* Main Content Area */}
      <div className="flex-1 flex overflow-hidden max-w-[1700px] w-full mx-auto p-6 gap-6">
        
        {/* Left Column: Flow Inputs */}
        <div className="w-[480px] flex flex-col gap-6 overflow-y-auto pr-2 custom-scrollbar shrink-0">
          
          {/* Step 1: Input prompt */}
          <div className="bg-slate-950/80 p-6 rounded-2xl border border-slate-800/80 shadow-xl space-y-4">
            <div className="flex items-center gap-2.5 text-emerald-400 font-semibold text-base">
              <span className="flex items-center justify-center w-7 h-7 rounded-lg bg-emerald-500/10 text-emerald-400 font-bold text-sm border border-emerald-500/20">
                1
              </span>
              <FileText className="w-5 h-5" />
              <span>Mô tả Infographic</span>
            </div>

            <textarea 
              className="w-full h-36 bg-slate-900 border border-slate-700/80 rounded-xl p-4 text-sm text-slate-100 placeholder-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/50 focus:border-emerald-500 transition-all resize-none leading-relaxed"
              placeholder="Nhập chủ đề hoặc nội dung cần sinh ảnh (Ví dụ: sinh ảnh infographic về các cách giải bài tập hàm ẩn toán 12)..."
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              disabled={imgLoading}
            />
          </div>

          {/* Step 2: Choose Template */}
          <div className="bg-slate-950/80 p-6 rounded-2xl border border-slate-800/80 shadow-xl space-y-4">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2.5 text-emerald-400 font-semibold text-base">
                <span className="flex items-center justify-center w-7 h-7 rounded-lg bg-emerald-500/10 text-emerald-400 font-bold text-sm border border-emerald-500/20">
                  2
                </span>
                <LayoutGrid className="w-5 h-5" />
                <span>Chọn loại Template</span>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-2.5">
              {TEMPLATES.map((tmpl) => {
                const isSelected = selectedTemplate === tmpl.id;
                return (
                  <button
                    key={tmpl.id}
                    onClick={() => setSelectedTemplate(tmpl.id)}
                    className={`p-3.5 rounded-xl border text-left transition-all flex flex-col gap-1 ${
                      isSelected
                        ? 'bg-emerald-950/40 border-emerald-500 text-white shadow-lg shadow-emerald-950/50'
                        : 'bg-slate-900/60 border-slate-800 text-slate-300 hover:border-slate-700 hover:bg-slate-900'
                    }`}
                  >
                    <div className="flex items-center justify-between w-full">
                      <span className="font-semibold text-sm">{tmpl.name}</span>
                      <span className="text-[11px] font-medium px-2 py-0.5 rounded bg-slate-800 text-slate-400">
                        {tmpl.category}
                      </span>
                    </div>
                    <p className="text-xs text-slate-400 leading-normal">{tmpl.desc}</p>
                  </button>
                );
              })}
            </div>

            {/* Brand Kit / Palette Options */}
            <div className="pt-2 border-t border-slate-800 space-y-2">
              <label className="text-xs font-semibold text-slate-300 flex items-center gap-1.5">
                <Palette className="w-4 h-4 text-emerald-400" /> Phong cách bảng màu
              </label>
              <div className="grid grid-cols-2 gap-2">
                {BRAND_KITS.map((bk) => (
                  <button
                    key={bk.id}
                    onClick={() => setSelectedBrandKit(bk)}
                    className={`p-2.5 rounded-lg border text-xs flex items-center gap-2 transition-all ${
                      selectedBrandKit.id === bk.id
                        ? 'border-emerald-500 bg-slate-900 text-white font-medium'
                        : 'border-slate-800 bg-slate-950 text-slate-400 hover:bg-slate-900'
                    }`}
                  >
                    <span className="w-4 h-4 rounded-full shrink-0 border border-white/20" style={{ backgroundColor: bk.primaryColor }}></span>
                    <span className="truncate">{bk.name}</span>
                  </button>
                ))}
              </div>
            </div>
          </div>

          {/* Action Generate Button */}
          <button
            onClick={handleGenerateImage}
            disabled={imgLoading || !prompt.trim()}
            className="w-full py-4 px-6 rounded-2xl bg-gradient-to-r from-emerald-600 via-teal-600 to-emerald-500 text-white font-bold text-base shadow-xl shadow-emerald-950/60 hover:from-emerald-500 hover:to-teal-500 disabled:opacity-50 disabled:cursor-not-allowed transition-all transform active:scale-[0.99] flex items-center justify-center gap-3 shrink-0"
          >
            {imgLoading ? (
              <>
                <Loader2 className="w-6 h-6 animate-spin text-white" />
                <span>Đang sinh ảnh AI...</span>
              </>
            ) : (
              <>
                <Sparkles className="w-5 h-5" />
                <span>Sinh Ảnh Infographic bằng AI 🚀</span>
              </>
            )}
          </button>
        </div>

        {/* Right Column: AI Generated Image Main Viewport */}
        <div className="flex-1 bg-slate-950/90 rounded-2xl border border-slate-800/80 shadow-2xl flex flex-col overflow-hidden relative">
          
          {/* Viewport Top Bar */}
          <div className="bg-slate-900/90 border-b border-slate-800 px-6 py-3 flex items-center justify-between shrink-0">
            <div className="flex items-center gap-2">
              <ImageIcon className="w-5 h-5 text-emerald-400" />
              <h2 className="font-semibold text-sm text-slate-200">
                Giao diện hiển thị kết quả trực tiếp
              </h2>
            </div>

            {generatedImageUrl && (
              <div className="flex items-center gap-2">
                <button
                  onClick={copyToClipboard}
                  className="px-3 py-1.5 rounded-lg bg-slate-800 text-slate-300 hover:bg-slate-700 text-xs font-medium transition-colors flex items-center gap-1.5"
                >
                  {copied ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                  {copied ? 'Đã sao chép' : 'Copy URL'}
                </button>
                <a
                  href={generatedImageUrl}
                  download="infographic.png"
                  target="_blank"
                  rel="noopener noreferrer"
                  className="px-3.5 py-1.5 rounded-lg bg-emerald-600 text-white hover:bg-emerald-500 text-xs font-semibold transition-colors flex items-center gap-1.5 shadow-md shadow-emerald-950"
                >
                  <Download className="w-3.5 h-3.5" />
                  Tải Ảnh Về
                </a>
              </div>
            )}
          </div>

          {/* Main Display Area */}
          <div className="flex-1 overflow-auto p-8 flex items-center justify-center relative bg-[radial-gradient(#1e293b_1px,transparent_1px)] [background-size:24px_24px]">
            
            {imgLoading && (
              <div className="flex flex-col items-center justify-center gap-4 text-center p-8 bg-slate-900/90 border border-slate-800 rounded-2xl shadow-2xl max-w-md z-10 animate-in fade-in zoom-in-95">
                <div className="w-16 h-16 rounded-full bg-emerald-500/10 border border-emerald-500/30 flex items-center justify-center">
                  <Loader2 className="w-8 h-8 text-emerald-400 animate-spin" />
                </div>
                <div>
                  <h3 className="text-lg font-bold text-white">AI đang vẽ Infographic...</h3>
                  <p className="text-xs text-slate-400 mt-1.5 leading-relaxed">{statusMessage}</p>
                </div>
                <div className="w-full bg-slate-800 h-1.5 rounded-full overflow-hidden mt-2">
                  <div className="bg-gradient-to-r from-emerald-500 to-teal-400 h-full w-full animate-pulse"></div>
                </div>
              </div>
            )}

            {errorMessage && !imgLoading && (
              <div className="flex flex-col items-center justify-center gap-3 text-center p-8 bg-rose-950/40 border border-rose-800/80 rounded-2xl shadow-2xl max-w-md z-10">
                <AlertCircle className="w-12 h-12 text-rose-500" />
                <div>
                  <h3 className="text-base font-bold text-rose-300">Không thể sinh ảnh</h3>
                  <p className="text-xs text-rose-400 mt-1">{errorMessage}</p>
                </div>
                <button
                  onClick={handleGenerateImage}
                  className="mt-2 px-4 py-2 bg-rose-700 hover:bg-rose-600 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                  Thử lại
                </button>
              </div>
            )}

            {!imgLoading && !errorMessage && !generatedImageUrl && (
              <div className="flex flex-col items-center justify-center text-center text-slate-500 p-8 max-w-lg">
                <div className="w-20 h-20 rounded-3xl bg-slate-900 border border-slate-800 flex items-center justify-center mb-6 shadow-inner">
                  <Sparkles className="w-10 h-10 text-slate-600" />
                </div>
                <h3 className="text-lg font-semibold text-slate-300">Sẵn sàng sinh ảnh Infographic</h3>
                <p className="text-sm text-slate-500 mt-2 leading-relaxed">
                  Nhập mô tả và chọn loại template ở cột bên trái, sau đó nhấn nút <strong className="text-emerald-400">Sinh Ảnh Infographic bằng AI</strong>. Ảnh kết quả sẽ được hiển thị trực tiếp ngay tại đây!
                </p>
              </div>
            )}

            {generatedImageUrl && !imgLoading && (
              <div className="flex flex-col items-center justify-center max-w-full max-h-full space-y-4 animate-in fade-in zoom-in-95">
                <div className="relative group rounded-2xl overflow-hidden border border-slate-700 shadow-2xl bg-slate-900">
                  <img
                    src={generatedImageUrl}
                    alt="AI Generated Infographic"
                    className="max-h-[75vh] w-auto object-contain rounded-xl shadow-2xl transition-transform duration-300 group-hover:scale-[1.01]"
                  />
                  <div className="absolute inset-0 bg-slate-950/40 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center gap-3 backdrop-blur-[2px]">
                    <a
                      href={generatedImageUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="px-4 py-2.5 rounded-xl bg-white/90 text-slate-950 font-bold text-xs hover:bg-white transition-colors flex items-center gap-1.5 shadow-xl"
                    >
                      <ExternalLink className="w-4 h-4" /> Mở Ảnh Gốc
                    </a>
                  </div>
                </div>

                <div className="flex items-center gap-3 text-xs text-slate-400 bg-slate-900/80 px-4 py-2 rounded-xl border border-slate-800">
                  <span className="flex items-center gap-1 text-emerald-400 font-medium">
                    <Check className="w-4 h-4" /> Đã sinh thành công
                  </span>
                  <span>•</span>
                  <span>Mô hình: gpt-image-2 (Quality: Low - 50đ/ảnh)</span>
                </div>
              </div>
            )}

          </div>
        </div>

      </div>
    </main>
  );
}
