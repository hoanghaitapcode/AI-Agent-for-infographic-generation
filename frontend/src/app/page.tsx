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
  Cloud,
  Server,
  Sliders,
  Maximize2,
  Cpu,
  Layers,
  ChevronLeft,
  ChevronRight,
  Coins,
  Receipt,
  Plus
} from 'lucide-react';

const EyedropperIcon = ({ className = "w-3.5 h-3.5" }: { className?: string }) => (
  <svg className={className} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
    <path d="m19 11-8-8-8.6 8.6a2 2 0 0 0 0 2.8l5.2 5.2c.8.8 2 .8 2.8 0L19 11Z"/>
    <path d="m5 2 5 5"/>
    <path d="M2 22s5.5-1.5 8-4"/>
    <path d="M22 2 15 9"/>
  </svg>
);

const ToggleSwitch = ({
  checked,
  onChange,
  disabled = false,
}: {
  checked: boolean;
  onChange: (val: boolean) => void;
  disabled?: boolean;
}) => (
  <button
    type="button"
    role="switch"
    aria-checked={checked}
    disabled={disabled}
    onClick={() => onChange(!checked)}
    className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none disabled:opacity-40 disabled:cursor-not-allowed ${
      checked ? 'bg-emerald-500 shadow-sm shadow-emerald-500/40' : 'bg-slate-700'
    }`}
  >
    <span
      className={`pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow-md ring-0 transition duration-200 ease-in-out ${
        checked ? 'translate-x-4' : 'translate-x-0'
      }`}
    />
  </button>
);

const INFOGRAPHIC_LAYOUTS = [
  { id: 'useful-bait', name: 'Bẫy nội dung (Useful Bait Infographic)', desc: 'Mẹo hữu ích, checklist, công thức nhanh thu hút người đọc' },
  { id: 'comparison', name: 'So sánh / Đối kháng (Versus/Comparison Infographic)', desc: 'Bảng đối chiếu 2 phương án A vs B, ưu nhược điểm' },
  { id: 'heavy-data', name: 'Dữ liệu lớn (Heavy Data Infographic)', desc: 'Biểu đồ số liệu, thống kê tỉ lệ %, phân tích chuyên sâu' },
  { id: 'roadmap', name: 'Bản đồ điều hướng (Road Map Infographic)', desc: 'Lộ trình từng chặng, sơ đồ chỉ dẫn hành trình' },
  { id: 'timeline', name: 'Dòng thời gian (Timeline Infographic)', desc: 'Tiến trình lịch sử, các mốc thời gian tuần tự' },
  { id: 'visualized-article', name: 'Hình ảnh hoá bài viết (Visualized Article Infographic)', desc: 'Tóm tắt bài viết, tài liệu dài thành đồ họa trực quan' },
  { id: 'none', name: 'None (Tự do)', desc: 'AI tự do sáng tạo bố cục tối ưu theo nội dung' },
];

const INFOGRAPHIC_STYLES = [
  { id: 'none', name: 'None (Mặc định)', desc: 'Phong cách tiêu chuẩn của AI' },
  { id: 'academic', name: 'Giáo dục học thuật', desc: 'Sư phạm, chuẩn mực, biểu đồ trực quan' },
  { id: 'corporate', name: 'Doanh nghiệp', desc: 'Tối giản, chuyên nghiệp, thanh lịch' },
  { id: 'cute', name: 'Dễ thương', desc: 'Nét vẽ tròn, màu pastel ngọt ngào' },
  { id: 'vietnamese-vintage', name: 'Cổ điển Việt Nam', desc: 'Phong cách Đông Dương, hoài niệm thập niên 80-90' },
  { id: 'classic-european', name: 'Cổ điển Âu', desc: 'Họa tiết Vintage châu Âu quý tộc' },
  { id: 'doodle', name: 'Vẽ tay doodle', desc: 'Nét bút sketchnote mộc mạc sáng tạo' },
  { id: 'flat', name: 'Flat design', desc: 'Thiết kế phẳng vector hiện đại' },
  { id: 'anime', name: 'Anime', desc: 'Hoạt hình phong cách Nhật Bản' },
  { id: '3d', name: '3D Render', desc: 'Đồ họa 3D isometric nổi khối sắc nét' },
  { id: 'vintage', name: 'Vintage', desc: 'Màu phim hoài niệm cổ điển' },
  { id: 'gradient-modern', name: 'Gradient modern', desc: 'Chuyển sắc hiện đại, phong cách tech' },
  { id: 'interactive', name: 'Interactive / Dashboard', desc: 'Mô phỏng giao diện dashboard số liệu' },
];

const PRESET_COLORS = [
  { name: 'Emerald', hex: '#126B5E' },
  { name: 'Tech Blue', hex: '#2563EB' },
  { name: 'Warm Orange', hex: '#F97316' },
  { name: 'Royal Purple', hex: '#7C3AED' },
  { name: 'Crimson', hex: '#DC2626' },
  { name: 'Teal Modern', hex: '#0D9488' },
  { name: 'Gold Yellow', hex: '#EAB308' },
  { name: 'Sky Blue', hex: '#0284C7' },
  { name: 'Slate Gray', hex: '#4B5563' },
  { name: 'Rose Pink', hex: '#EC4899' },
];

function hexToRgb(hex: string): string {
  const clean = hex.replace('#', '');
  let r = 0, g = 0, b = 0;
  if (clean.length === 3) {
    r = parseInt(clean[0] + clean[0], 16) || 0;
    g = parseInt(clean[1] + clean[1], 16) || 0;
    b = parseInt(clean[2] + clean[2], 16) || 0;
  } else if (clean.length >= 6) {
    r = parseInt(clean.substring(0, 2), 16) || 0;
    g = parseInt(clean.substring(2, 4), 16) || 0;
    b = parseInt(clean.substring(4, 6), 16) || 0;
  }
  return `rgb(${r}, ${g}, ${b})`;
}

function rgbToHex(rgbStr: string): string {
  const nums = rgbStr.match(/\d+/g);
  if (!nums || nums.length < 3) return '#126B5E';
  const r = Math.min(255, Math.max(0, parseInt(nums[0]))).toString(16).padStart(2, '0');
  const g = Math.min(255, Math.max(0, parseInt(nums[1]))).toString(16).padStart(2, '0');
  const b = Math.min(255, Math.max(0, parseInt(nums[2]))).toString(16).padStart(2, '0');
  return `#${r}${g}${b}`.toUpperCase();
}

const MODELS = [
  { id: 'gpt-image-2', name: 'GPT-Image-2', tag: 'Mặc định', desc: 'Chuẩn xác, vẽ chữ & tiếng Việt tốt' },
  { id: 'gpt-image-2.5-flare', name: 'GPT-Image-2.5 Flare', tag: 'Mới', desc: 'Chi tiết cao, hiệu ứng ánh sáng' },
  { id: 'gpt-image-2.5-sunburst', name: 'GPT-Image-2.5 Sunburst', tag: 'Mới', desc: 'Màu sắc sống động, độ tương phản' },
];

const ASPECT_RATIOS = [
  { id: '1:1', label: '1:1 (Vuông)', desc: 'Instagram, Avatar', sizes: { '1K': '1024x1024', '2K': '1536x1536', '4K': '2048x2048' } },
  { id: '16:9', label: '16:9 (Ngang)', desc: 'Slide, Web, Video', sizes: { '1K': '1280x720', '2K': '2560x1440', '4K': '3840x2160' } },
  { id: '9:16', label: '9:16 (Dọc)', desc: 'Story, TikTok, Mobile', sizes: { '1K': '720x1280', '2K': '1440x2560', '4K': '2160x3840' } },
  { id: '4:3', label: '4:3 (Ngang chuẩn)', desc: 'Báo cáo, Trình chiếu', sizes: { '1K': '1024x768', '2K': '2048x1536', '4K': '3200x2400' } },
  { id: '3:4', label: '3:4 (Dọc chuẩn)', desc: 'Tài liệu A4, Infographic', sizes: { '1K': '768x1024', '2K': '1536x2048', '4K': '2400x3200' } },
  { id: '3:2', label: '3:2 (Ngang ảnh)', desc: 'Nhiếp ảnh tiêu chuẩn', sizes: { '1K': '1536x1024', '2K': '2400x1600', '4K': '3360x2240' } },
  { id: '2:3', label: '2:3 (Dọc ảnh)', desc: 'Poster dọc, Pinterest', sizes: { '1K': '1024x1536', '2K': '1600x2400', '4K': '2240x3360' } },
  { id: '2.35:1', label: '2.35:1 (Cinematic)', desc: 'Banner điện ảnh siêu rộng', sizes: { '1K': '1280x544', '2K': '2560x1088', '4K': '3840x1632' } },
];

const QUALITIES = [
  { id: 'low', name: 'Low', desc: 'Rẻ nhất, sinh cực nhanh' },
  { id: 'medium', name: 'Medium', desc: 'Cân bằng độ nét và tốc độ' },
  { id: 'high', name: 'High', desc: 'Cực nét cho in ấn (Jobs nền)' },
];

const BACKGROUNDS = [
  { id: 'opaque', name: 'Nền đục (Opaque)', desc: 'Nền màu đầy đủ phối cảnh' },
  { id: 'transparent', name: 'Trong suốt (Transparent)', desc: 'PNG tách nền có kênh Alpha (0đ phụ thu)' },
];

// Bảng giá chính thức đồng bộ từ GET /v1/pricing của GPTi2.store
const PRICING_TIERS: Record<string, Record<string, number>> = {
  "1024x1024": { low: 50, medium: 340, high: 1340 },
  "1536x1536": { low: 60, medium: 480, high: 1910 },
  "2048x2048": { low: 80, medium: 680, high: 2720 },
  "1280x720":  { low: 50, medium: 190, high: 730 },
  "2560x1440": { low: 50, medium: 350, high: 1400 },
  "3840x2160": { low: 80, medium: 640, high: 2540 },
  "720x1280":  { low: 50, medium: 190, high: 730 },
  "1440x2560": { low: 50, medium: 350, high: 1400 },
  "2160x3840": { low: 80, medium: 640, high: 2540 },
  "1024x768":  { low: 50, medium: 230, high: 920 },
  "2048x1536": { low: 50, medium: 430, high: 1690 },
  "3200x2400": { low: 90, medium: 800, high: 3180 },
  "768x1024":  { low: 50, medium: 230, high: 920 },
  "1536x2048": { low: 50, medium: 430, high: 1690 },
  "2400x3200": { low: 90, medium: 800, high: 3180 },
  "1536x1024": { low: 50, medium: 280, high: 1090 },
  "2400x1600": { low: 50, medium: 440, high: 1760 },
  "3360x2240": { low: 90, medium: 720, high: 2880 },
  "1024x1536": { low: 50, medium: 280, high: 1090 },
  "1600x2400": { low: 50, medium: 440, high: 1760 },
  "2240x3360": { low: 90, medium: 720, high: 2880 },
  "1280x544":  { low: 50, medium: 130, high: 500 },
  "2560x1088": { low: 50, medium: 230, high: 920 },
  "3840x1632": { low: 50, medium: 400, high: 1590 },
};

function getUnitPrice(size: string, quality: string): number {
  return PRICING_TIERS[size]?.[quality] ?? 50;
}

export default function StreamlinedPage() {
  const [prompt, setPrompt] = useState('sinh ảnh infographic về các cách giải bài tập hàm ẩn toán 12');

  // Option toggles & values (Bật / Tắt chèn vào prompt)
  const [enableLayout, setEnableLayout] = useState(true);
  const [selectedLayout, setSelectedLayout] = useState('useful-bait');

  const [enableStyle, setEnableStyle] = useState(true);
  const [selectedStyle, setSelectedStyle] = useState('none');

  const [enableColor, setEnableColor] = useState(true);
  const [primaryColor, setPrimaryColor] = useState('#126B5E');
  const [colorFormat, setColorFormat] = useState<'hex' | 'rgb'>('hex');
  const [savedColors, setSavedColors] = useState<string[]>([
    '#126B5E', '#2563EB', '#F97316', '#7C3AED', '#0D9488', '#DC2626'
  ]);
  const colorInputRef = useRef<HTMLInputElement>(null);

  const handlePickEyeDropper = async () => {
    if (typeof window !== 'undefined' && 'EyeDropper' in window) {
      try {
        const eyeDropper = new (window as any).EyeDropper();
        const result = await eyeDropper.open();
        if (result?.sRGBHex) {
          setPrimaryColor(result.sRGBHex.toUpperCase());
        }
      } catch {
        // User cancelled Eyedropper
      }
    } else {
      alert('Trình duyệt của bạn hiện chưa hỗ trợ EyeDropper API (Hỗ trợ tốt nhất trên Chrome, Edge). Bạn hãy bấm vào ô màu để chọn qua Color Picker nhé!');
    }
  };

  const handleSaveCurrentColor = () => {
    const formatted = primaryColor.toUpperCase();
    if (!savedColors.includes(formatted)) {
      setSavedColors(prev => [formatted, ...prev.slice(0, 11)]);
    }
  };

  const getFullPrompt = () => {
    let prefix = 'Tạo ảnh infographic chuyên nghiệp';

    // 1. Ghép Bố cục nếu được bật và khác 'none'
    if (enableLayout && selectedLayout !== 'none') {
      const layoutObj = INFOGRAPHIC_LAYOUTS.find(l => l.id === selectedLayout);
      if (layoutObj) {
        prefix += `, bố cục dạng ${layoutObj.name}`;
      }
    }

    // 2. Ghép Phong cách nếu được bật và khác 'none'
    if (enableStyle && selectedStyle !== 'none') {
      const styleObj = INFOGRAPHIC_STYLES.find(s => s.id === selectedStyle);
      if (styleObj) {
        prefix += `, phong cách ${styleObj.name}`;
      }
    }

    // 3. Ghép Màu chủ đạo nếu được bật
    if (enableColor && primaryColor) {
      const colorVal = colorFormat === 'rgb' ? hexToRgb(primaryColor) : primaryColor.toUpperCase();
      prefix += `, màu chủ đạo ${colorVal}`;
    }

    let p = `${prefix}. Nội dung: ${prompt.trim()}`;

    // 4. Ghép Nền trong suốt
    if (selectedBackground === 'transparent') {
      p += `. Yêu cầu nền trong suốt (transparent background PNG), chỉ vẽ các đối tượng đồ họa, icon, sơ đồ biểu đồ và chữ nổi trên nền rỗng, không vẽ khung nền chữ nhật màu đặc bao kín xung quanh.`;
    }

    return p;
  };

  // AI Configurations according to GPTi2Store docs
  const [selectedModel, setSelectedModel] = useState('gpt-image-2');
  const [selectedRatio, setSelectedRatio] = useState('1:1');
  const [selectedResolution, setSelectedResolution] = useState<'1K' | '2K' | '4K'>('1K');
  const [selectedQuality, setSelectedQuality] = useState('low');
  const [selectedBackground, setSelectedBackground] = useState('opaque');
  const [numImages, setNumImages] = useState(1);

  // Status & Image states
  const [imgLoading, setImgLoading] = useState(false);
  const [statusMessage, setStatusMessage] = useState('');
  const [errorMessage, setErrorMessage] = useState('');
  const [generatedImages, setGeneratedImages] = useState<string[]>([]);
  const [selectedImageIndex, setSelectedImageIndex] = useState(0);
  const [viewMode, setViewMode] = useState<'focus' | 'grid'>('grid');
  const [copied, setCopied] = useState(false);
  const [downloadingIndex, setDownloadingIndex] = useState<number | 'all' | null>(null);
  const [showCheckerboard, setShowCheckerboard] = useState(false);

  const pollTimerRef = useRef<NodeJS.Timeout | null>(null);

  // Tính toán size cụ thể dựa trên ratio và resolution
  const currentRatioObj = ASPECT_RATIOS.find(r => r.id === selectedRatio) || ASPECT_RATIOS[0];
  const calculatedSize = currentRatioObj.sizes[selectedResolution];

  // Tính toán chi phí chính xác
  const unitPrice = getUnitPrice(calculatedSize, selectedQuality);
  const totalPrice = unitPrice * numImages;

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
    let consecutiveErrors = 0;
    const maxAttempts = 120; // 180 seconds

    if (pollTimerRef.current) {
      clearInterval(pollTimerRef.current);
    }

    pollTimerRef.current = setInterval(async () => {
      attempts++;
      try {
        const res = await getJobStatus(jobId);
        consecutiveErrors = 0; // Reset network error counter

        if (res.status === 'done') {
          if (pollTimerRef.current) clearInterval(pollTimerRef.current);
          
          let urls: string[] = [];
          if (res.assetUrls && Array.isArray(res.assetUrls) && res.assetUrls.length > 0) {
            urls = res.assetUrls.map(resolveAssetUrl);
          } else if (res.assetUrl) {
            urls = [resolveAssetUrl(res.assetUrl)];
          }

          setGeneratedImages(urls);
          setSelectedImageIndex(0);
          setStatusMessage(`Tạo ${urls.length} ảnh AI thành công!`);
          setImgLoading(false);
        } else if (res.status === 'failed') {
          if (pollTimerRef.current) clearInterval(pollTimerRef.current);
          setErrorMessage(res.error || 'Tạo ảnh thất bại từ GPTi2Store');
          setImgLoading(false);
        } else {
          setStatusMessage(`GPTi2Store đang xử lý ảnh (${selectedModel} - ${calculatedSize})... (${Math.round(attempts * 1.5)}s)`);
        }
      } catch (err: any) {
        consecutiveErrors++;
        console.warn(`Polling attempt error (${consecutiveErrors}/5):`, err);
        if (consecutiveErrors >= 5) {
          if (pollTimerRef.current) clearInterval(pollTimerRef.current);
          setErrorMessage(err.message || 'Mất kết nối với máy chủ (thử lại thất bại 5 lần)');
          setImgLoading(false);
        } else {
          setStatusMessage(`Đang duy trì kết nối kiểm tra tiến trình... (lần ${consecutiveErrors}/5)`);
        }
      }

      if (attempts >= maxAttempts) {
        if (pollTimerRef.current) clearInterval(pollTimerRef.current);
        setErrorMessage('Hết thời gian chờ (Timeout 180s). Vui lòng thử lại.');
        setImgLoading(false);
      }
    }, 1500);
  };

  const handleGenerateImage = async () => {
    if (!prompt.trim() || imgLoading) return;

    const fullPrompt = getFullPrompt();

    setImgLoading(true);
    setErrorMessage('');
    setGeneratedImages([]);
    setSelectedImageIndex(0);
    setStatusMessage(`Server đang gửi yêu cầu tới GPTi2.store (${selectedModel}, ${calculatedSize}, ${selectedQuality}, ${numImages} ảnh - ${totalPrice.toLocaleString('vi-VN')}đ)...`);

    try {
      const res = await generateImage(fullPrompt, {
        model: selectedModel,
        size: calculatedSize,
        quality: selectedQuality,
        background: selectedBackground,
        n: numImages,
      });

      if (res.status === 'done') {
        let urls: string[] = [];
        if (res.assetUrls && Array.isArray(res.assetUrls) && res.assetUrls.length > 0) {
          urls = res.assetUrls.map(resolveAssetUrl);
        } else if (res.assetUrl) {
          urls = [resolveAssetUrl(res.assetUrl)];
        }
        setGeneratedImages(urls);
        setSelectedImageIndex(0);
        setStatusMessage(`Tạo ${urls.length} ảnh AI thành công!`);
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

  const downloadSingleImage = async (url: string, filename: string, index?: number) => {
    if (!url) return;
    if (index !== undefined) setDownloadingIndex(index);
    try {
      // 1. Tải dữ liệu ảnh dưới dạng Blob qua fetch để kích hoạt tải file thật sự vào máy tính
      const res = await fetch(url, { mode: 'cors' });
      if (!res.ok) throw new Error(`HTTP error ${res.status}`);
      const blob = await res.blob();

      // 2. Tạo blob URL cục bộ (same-origin scheme)
      const blobUrl = window.URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = blobUrl;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      setTimeout(() => window.URL.revokeObjectURL(blobUrl), 2000);
    } catch (err) {
      console.warn('Direct blob download failed, falling back to attachment URL:', err);
      // Fallback cho Cloudinary: Thêm cờ fl_attachment để Cloudinary trả về Content-Disposition: attachment
      if (url.includes('cloudinary.com') && url.includes('/upload/')) {
        const cleanName = filename.replace(/\.[^/.]+$/, '');
        const attachUrl = url.replace('/upload/', `/upload/fl_attachment:${cleanName}/`);
        const link = document.createElement('a');
        link.href = attachUrl;
        link.target = '_blank';
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
      } else {
        const link = document.createElement('a');
        link.href = url;
        link.target = '_blank';
        link.download = filename;
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
      }
    } finally {
      if (index !== undefined) setDownloadingIndex(null);
    }
  };

  const handleDownloadAll = async () => {
    if (generatedImages.length === 0) return;
    setDownloadingIndex('all');
    try {
      for (let i = 0; i < generatedImages.length; i++) {
        await downloadSingleImage(generatedImages[i], `infographic-option-${i + 1}.png`);
        if (i < generatedImages.length - 1) {
          await new Promise(resolve => setTimeout(resolve, 400));
        }
      }
    } finally {
      setDownloadingIndex(null);
    }
  };

  const activeImageUrl = generatedImages[selectedImageIndex] || '';
  const isCloudinary = activeImageUrl.includes('cloudinary.com');
  const isLocalBackend = activeImageUrl.includes('localhost:18080') || activeImageUrl.startsWith('/api/v1/assets/');

  const isTransparentActive = showCheckerboard || selectedBackground === 'transparent';
  const checkerboardClass = isTransparentActive
    ? 'bg-[repeating-conic-gradient(#1e293b_0%_25%,#0f172a_0%_50%)] [background-size:24px_24px]'
    : 'bg-slate-950';

  const copyToClipboard = () => {
    if (!activeImageUrl) return;
    navigator.clipboard.writeText(activeImageUrl);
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
            <p className="text-xs text-slate-400">Trực quan hóa Infographic bằng AI (GPTi2.store & Cloudinary CDN)</p>
          </div>
        </div>

        <div className="flex items-center gap-3">
          {/* Dynamic Price Tag in Header */}
          <div className="bg-gradient-to-r from-emerald-950/90 to-teal-950/90 text-emerald-400 border border-emerald-700/60 px-3.5 py-1.5 rounded-full font-medium flex items-center gap-2 shadow-md">
            <Coins className="w-4 h-4 text-emerald-400" />
            <span className="text-xs">
              <strong className="text-white font-bold">{unitPrice.toLocaleString('vi-VN')}đ</strong> / ảnh 
              {numImages > 1 && (
                <span className="text-emerald-300 ml-1.5 font-normal">
                  (Tổng: <strong className="text-white font-bold">{totalPrice.toLocaleString('vi-VN')}đ</strong> cho {numImages} ảnh)
                </span>
              )}
            </span>
          </div>

          <span className="text-xs bg-sky-950/80 text-sky-400 border border-sky-800/80 px-3 py-1.5 rounded-full font-medium flex items-center gap-1.5">
            <Cloud className="w-3.5 h-3.5" />
            Cloudinary Auto-Retry (3x)
          </span>
        </div>
      </header>

      {/* Main Content Area */}
      <div className="flex-1 flex overflow-hidden max-w-[1780px] w-full mx-auto p-6 gap-6">
        
        {/* Left Column: Form Inputs & Settings */}
        <div className="w-[510px] flex flex-col gap-5 overflow-y-auto pr-2 custom-scrollbar shrink-0">
          
          {/* Step 1: Input prompt */}
          <div className="bg-slate-950/80 p-5 rounded-2xl border border-slate-800/80 shadow-xl space-y-3">
            <div className="flex items-center gap-2 text-emerald-400 font-semibold text-sm">
              <span className="flex items-center justify-center w-6 h-6 rounded-lg bg-emerald-500/10 text-emerald-400 font-bold text-xs border border-emerald-500/20">
                1
              </span>
              <FileText className="w-4 h-4" />
              <span>Nội dung & Ý tưởng Infographic</span>
            </div>

            <textarea 
              className="w-full h-28 bg-slate-900 border border-slate-700/80 rounded-xl p-3.5 text-sm text-slate-100 placeholder-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/50 focus:border-emerald-500 transition-all resize-none leading-relaxed"
              placeholder="Nhập nội dung cần vẽ infographic (Ví dụ: các bước giải bài tập hàm ẩn toán 12, so sánh năng lượng mặt trời và gió)..."
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              disabled={imgLoading}
            />
          </div>

          {/* Step 2: AI Settings (Model, Ratio, Resolution, Quality, Background, Count) */}
          <div className="bg-slate-950/80 p-5 rounded-2xl border border-slate-800/80 shadow-xl space-y-4">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2 text-emerald-400 font-semibold text-sm">
                <span className="flex items-center justify-center w-6 h-6 rounded-lg bg-emerald-500/10 text-emerald-400 font-bold text-xs border border-emerald-500/20">
                  2
                </span>
                <Sliders className="w-4 h-4" />
                <span>Cấu hình mô hình AI (GPTi2.store)</span>
              </div>
              <span className="text-[11px] font-mono px-2 py-0.5 rounded bg-slate-800 text-emerald-400 border border-slate-700">
                {calculatedSize}
              </span>
            </div>

            {/* Model Selection */}
            <div className="space-y-1.5">
              <label className="text-xs font-semibold text-slate-300 flex items-center gap-1.5">
                <Cpu className="w-3.5 h-3.5 text-emerald-400" /> Chọn Model (Cùng mức giá)
              </label>
              <div className="grid grid-cols-1 gap-1.5">
                {MODELS.map((m) => (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => setSelectedModel(m.id)}
                    className={`p-2.5 rounded-xl border text-left text-xs transition-all flex items-center justify-between ${
                      selectedModel === m.id
                        ? 'bg-emerald-950/40 border-emerald-500 text-white font-medium shadow-md'
                        : 'bg-slate-900/60 border-slate-800 text-slate-300 hover:border-slate-700 hover:bg-slate-900'
                    }`}
                  >
                    <div>
                      <div className="font-semibold text-slate-200 flex items-center gap-1.5">
                        {m.name}
                        {m.tag && (
                          <span className={`text-[10px] px-1.5 py-0.2 rounded font-normal ${
                            m.tag === 'Mặc định' ? 'bg-emerald-900/80 text-emerald-300' : 'bg-amber-900/80 text-amber-300'
                          }`}>
                            {m.tag}
                          </span>
                        )}
                      </div>
                      <div className="text-[11px] text-slate-400 mt-0.5">{m.desc}</div>
                    </div>
                    {selectedModel === m.id && <Check className="w-4 h-4 text-emerald-400 shrink-0" />}
                  </button>
                ))}
              </div>
            </div>

            {/* Aspect Ratio */}
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <label className="text-xs font-semibold text-slate-300 flex items-center gap-1.5">
                  <Maximize2 className="w-3.5 h-3.5 text-emerald-400" /> Tỉ lệ khung hình
                </label>
                <span className="text-[11px] text-slate-400">{currentRatioObj.desc}</span>
              </div>
              <div className="grid grid-cols-4 gap-1.5">
                {ASPECT_RATIOS.map((r) => (
                  <button
                    key={r.id}
                    type="button"
                    onClick={() => setSelectedRatio(r.id)}
                    className={`py-2 px-1.5 rounded-lg border text-center text-xs font-medium transition-all ${
                      selectedRatio === r.id
                        ? 'bg-emerald-600 text-white border-emerald-500 shadow-md'
                        : 'bg-slate-900/70 border-slate-800 text-slate-300 hover:bg-slate-850 hover:border-slate-700'
                    }`}
                  >
                    {r.id}
                  </button>
                ))}
              </div>
            </div>

            {/* Resolution Selector (1K, 2K, 4K) */}
            <div className="space-y-1.5">
              <label className="text-xs font-semibold text-slate-300 flex items-center gap-1.5">
                <Layers className="w-3.5 h-3.5 text-emerald-400" /> Độ phân giải ({calculatedSize})
              </label>
              <div className="grid grid-cols-3 gap-2">
                {(['1K', '2K', '4K'] as const).map((res) => {
                  const sizeForRes = currentRatioObj.sizes[res];
                  const priceForRes = getUnitPrice(sizeForRes, selectedQuality);
                  return (
                    <button
                      key={res}
                      type="button"
                      onClick={() => setSelectedResolution(res)}
                      className={`p-2 rounded-xl border text-center transition-all ${
                        selectedResolution === res
                          ? 'border-emerald-500 bg-emerald-950/30 text-white font-semibold shadow-md'
                          : 'border-slate-800 bg-slate-900 text-slate-400 hover:bg-slate-850'
                      }`}
                    >
                      <div className="text-xs font-medium flex items-center justify-center gap-1">
                        {res}
                        <span className="text-[10px] text-emerald-400 font-mono">({priceForRes}đ)</span>
                      </div>
                      <div className="text-[10px] text-slate-400 mt-0.5">{sizeForRes}</div>
                    </button>
                  );
                })}
              </div>
            </div>

            {/* Quality & Background Grid */}
            <div className="grid grid-cols-2 gap-3 pt-1">
              {/* Quality with Dynamic Pricing Badge */}
              <div className="space-y-1.5">
                <label className="text-xs font-semibold text-slate-300">Chất lượng</label>
                <div className="flex flex-col gap-1.5">
                  {QUALITIES.map((q) => {
                    const priceForQuality = getUnitPrice(calculatedSize, q.id);
                    return (
                      <button
                        key={q.id}
                        type="button"
                        onClick={() => setSelectedQuality(q.id)}
                        className={`p-2 rounded-lg border text-left text-xs transition-all ${
                          selectedQuality === q.id
                            ? 'border-emerald-500 bg-emerald-950/40 text-white font-medium'
                            : 'border-slate-800 bg-slate-900 text-slate-400 hover:bg-slate-850'
                        }`}
                      >
                        <div className="flex items-center justify-between">
                          <span className="font-semibold">{q.name}</span>
                          <span className="text-[11px] px-1.5 py-0.5 rounded font-mono font-bold bg-slate-800 text-emerald-400 border border-slate-700">
                            {priceForQuality.toLocaleString('vi-VN')}đ
                          </span>
                        </div>
                        <div className="text-[10px] text-slate-400 mt-0.5">{q.desc}</div>
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Background */}
              <div className="space-y-1.5">
                <label className="text-xs font-semibold text-slate-300">Nền ảnh</label>
                <div className="flex flex-col gap-1.5">
                  {BACKGROUNDS.map((bg) => (
                    <button
                      key={bg.id}
                      type="button"
                      onClick={() => setSelectedBackground(bg.id)}
                      className={`p-2 rounded-lg border text-left text-xs transition-all ${
                        selectedBackground === bg.id
                          ? 'border-emerald-500 bg-emerald-950/40 text-white font-medium'
                          : 'border-slate-800 bg-slate-900 text-slate-400 hover:bg-slate-850'
                      }`}
                    >
                      <div className="font-medium text-slate-200">{bg.name}</div>
                      <div className="text-[10px] text-slate-400 mt-0.5 leading-tight">{bg.desc}</div>
                    </button>
                  ))}
                </div>
                {selectedBackground === 'transparent' && (
                  <div className="text-[10px] text-emerald-300 bg-emerald-950/40 border border-emerald-500/30 p-2 rounded-lg leading-relaxed mt-1">
                    💡 <strong>Nền trong suốt:</strong> Hệ thống tự động yêu cầu AI vẽ icon/đối tượng trên nền alpha rỗng (không vẽ khung nền đặc kín), xuất file PNG dễ chèn vào slide PowerPoint hay Figma/Canva.
                  </div>
                )}
              </div>
            </div>

            {/* Number of Images (N) */}
            <div className="space-y-1.5 pt-1">
              <div className="flex items-center justify-between text-xs font-semibold text-slate-300">
                <span>Số lượng ảnh cần sinh (N)</span>
                <span className="text-emerald-400 font-bold">{numImages} ảnh</span>
              </div>
              <div className="grid grid-cols-4 gap-2">
                {[1, 2, 3, 4].map((num) => (
                  <button
                    key={num}
                    type="button"
                    onClick={() => setNumImages(num)}
                    className={`py-2 rounded-lg border text-xs font-bold transition-all ${
                      numImages === num
                        ? 'bg-emerald-600 text-white border-emerald-500 shadow-md'
                        : 'bg-slate-900 border-slate-800 text-slate-400 hover:bg-slate-850'
                    }`}
                  >
                    {num} ảnh
                  </button>
                ))}
              </div>
            </div>

          </div>

          {/* Live Price Estimation Card */}
          <div className="bg-gradient-to-br from-slate-950 via-slate-900 to-emerald-950/40 border border-emerald-500/40 rounded-2xl p-4 shadow-xl space-y-3">
            <div className="flex items-center justify-between border-b border-slate-800/80 pb-2.5">
              <div className="flex items-center gap-2 text-emerald-400 font-bold text-xs uppercase tracking-wider">
                <Receipt className="w-4 h-4 text-emerald-400" />
                <span>Bảng giá ước tính theo Option</span>
              </div>
              <div className="text-right">
                <span className="text-xs text-slate-400 mr-1.5">Tổng thanh toán:</span>
                <span className="text-xl font-black text-emerald-400 tracking-tight">
                  {totalPrice.toLocaleString('vi-VN')} <span className="text-xs font-semibold text-emerald-500">VNĐ</span>
                </span>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-2.5 text-xs text-slate-300 bg-slate-950/80 p-3 rounded-xl border border-slate-800/70">
              <div className="flex items-center justify-between">
                <span className="text-slate-400">Đơn giá 1 ảnh:</span>
                <span className="font-semibold text-emerald-300">{unitPrice.toLocaleString('vi-VN')} đ</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-400">Số lượng ảnh (N):</span>
                <span className="font-semibold text-white">× {numImages} ảnh</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-400">Độ phân giải:</span>
                <span className="font-medium text-slate-300">{calculatedSize} ({selectedResolution})</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-400">Chất lượng:</span>
                <span className="font-medium text-slate-300 capitalize">{selectedQuality}</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-400">Phụ thu nền trong suốt:</span>
                <span className="font-medium text-emerald-400">0 đ (Miễn phí)</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-400">Phí mô tả ngắn (&lt;1.5K token):</span>
                <span className="font-medium text-emerald-400">0 đ (Miễn phí)</span>
              </div>
            </div>

            <p className="text-[11px] text-slate-400 leading-relaxed italic">
              * Giá tiền được tính đúng theo bảng giá chính thức từ <code className="text-emerald-400 bg-slate-900 px-1 py-0.5 rounded text-[10px]">/v1/pricing</code> của GPTi2.store. Hệ thống tự động hoàn tiền nếu tạo thất bại.
            </p>
          </div>

          {/* Step 3: Layout, Style & Brand Color */}
          <div className="bg-slate-950/80 p-5 rounded-2xl border border-slate-800/80 shadow-xl space-y-4">
            <div className="flex items-center justify-between border-b border-slate-800 pb-3">
              <div className="flex items-center gap-2 text-emerald-400 font-semibold text-sm">
                <span className="flex items-center justify-center w-6 h-6 rounded-lg bg-emerald-500/10 text-emerald-400 font-bold text-xs border border-emerald-500/20">
                  3
                </span>
                <Sliders className="w-4 h-4" />
                <span>Bố cục, Phong cách & Màu sắc</span>
              </div>
              <span className="text-[11px] text-slate-400 font-medium">Bật/tắt tùy ý</span>
            </div>

            {/* Sub-section 3A: Bố Cục Infographic */}
            <div className="space-y-2.5">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-200">
                  <LayoutGrid className="w-3.5 h-3.5 text-emerald-400" />
                  <span>Bố cục Infographic</span>
                  <span className={`text-[10px] px-1.5 py-0.5 rounded font-semibold ${enableLayout ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-slate-800 text-slate-500'}`}>
                    {enableLayout ? 'BẬT' : 'TẮT'}
                  </span>
                </div>
                <ToggleSwitch checked={enableLayout} onChange={setEnableLayout} />
              </div>

              {enableLayout ? (
                <div className="grid grid-cols-2 gap-2 animate-in fade-in duration-200">
                  {INFOGRAPHIC_LAYOUTS.map((layout) => {
                    const isSelected = selectedLayout === layout.id;
                    return (
                      <button
                        key={layout.id}
                        type="button"
                        onClick={() => setSelectedLayout(layout.id)}
                        className={`p-2.5 rounded-xl border text-left transition-all flex flex-col justify-between min-h-[58px] ${
                          isSelected
                            ? 'bg-emerald-950/40 border-emerald-500 text-white shadow-md ring-1 ring-emerald-500/30'
                            : 'bg-slate-900/60 border-slate-800 text-slate-300 hover:border-slate-700 hover:bg-slate-900'
                        }`}
                      >
                        <div className="flex items-center justify-between w-full">
                          <span className="font-semibold text-xs leading-snug line-clamp-1">{layout.name}</span>
                          {isSelected && <Check className="w-3 h-3 text-emerald-400 shrink-0" />}
                        </div>
                        <span className="text-[10px] text-slate-400 mt-1 line-clamp-2 leading-relaxed">{layout.desc}</span>
                      </button>
                    );
                  })}
                </div>
              ) : (
                <div className="text-[11px] text-slate-500 bg-slate-900/40 border border-slate-800/60 p-2.5 rounded-xl italic">
                  Đang tắt: Không chèn yêu cầu bố cục vào prompt (AI tự do sắp xếp tối ưu theo nội dung).
                </div>
              )}
            </div>

            {/* Sub-section 3B: Phong Cách Thiết Kế */}
            <div className="space-y-2.5 pt-3 border-t border-slate-800/80">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-200">
                  <Sparkles className="w-3.5 h-3.5 text-emerald-400" />
                  <span>Phong cách thiết kế</span>
                  <span className={`text-[10px] px-1.5 py-0.5 rounded font-semibold ${enableStyle ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-slate-800 text-slate-500'}`}>
                    {enableStyle ? 'BẬT' : 'TẮT'}
                  </span>
                </div>
                <ToggleSwitch checked={enableStyle} onChange={setEnableStyle} />
              </div>

              {enableStyle ? (
                <div className="flex flex-wrap gap-1.5 animate-in fade-in duration-200">
                  {INFOGRAPHIC_STYLES.map((style) => {
                    const isSelected = selectedStyle === style.id;
                    return (
                      <button
                        key={style.id}
                        type="button"
                        onClick={() => setSelectedStyle(style.id)}
                        className={`px-2.5 py-1.5 rounded-lg border text-xs font-medium transition-all flex items-center gap-1.5 ${
                          isSelected
                            ? 'bg-emerald-600 text-white border-emerald-500 shadow-md shadow-emerald-950/40'
                            : 'bg-slate-900/80 border-slate-800 text-slate-300 hover:border-slate-700 hover:text-white'
                        }`}
                        title={style.desc}
                      >
                        <span>{style.name}</span>
                        {isSelected && <Check className="w-3 h-3 text-white" />}
                      </button>
                    );
                  })}
                </div>
              ) : (
                <div className="text-[11px] text-slate-500 bg-slate-900/40 border border-slate-800/60 p-2.5 rounded-xl italic">
                  Đang tắt: Không chèn phong cách vào prompt (AI tự chọn phong cách trung tính).
                </div>
              )}
            </div>

            {/* Sub-section 3C: Màu Sắc Chủ Đạo */}
            <div className="space-y-3 pt-3 border-t border-slate-800/80">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-200">
                  <Palette className="w-3.5 h-3.5 text-emerald-400" />
                  <span>Màu sắc chủ đạo</span>
                  <span className={`text-[10px] px-1.5 py-0.5 rounded font-semibold ${enableColor ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-slate-800 text-slate-500'}`}>
                    {enableColor ? 'BẬT' : 'TẮT'}
                  </span>
                </div>
                <ToggleSwitch checked={enableColor} onChange={setEnableColor} />
              </div>

              {enableColor ? (
                <div className="space-y-3 animate-in fade-in duration-200">
                  {/* Tooling Bar: Color Swatch + Eyedropper + HEX/RGB Input */}
                  <div className="flex items-center gap-2 bg-slate-900 p-2 rounded-xl border border-slate-800">
                    {/* Color Swatch triggering native picker */}
                    <div className="relative group shrink-0">
                      <div
                        onClick={() => colorInputRef.current?.click()}
                        className="w-10 h-10 rounded-lg cursor-pointer border-2 border-white/20 shadow-md hover:scale-105 transition-transform flex items-center justify-center relative overflow-hidden"
                        style={{ backgroundColor: primaryColor }}
                        title="Bấm để mở Color Picker"
                      >
                        <div className="absolute inset-0 bg-black/20 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center text-white">
                          <Palette className="w-4 h-4 drop-shadow" />
                        </div>
                      </div>
                      <input
                        ref={colorInputRef}
                        type="color"
                        value={primaryColor.startsWith('#') && primaryColor.length === 7 ? primaryColor : '#126B5E'}
                        onChange={(e) => setPrimaryColor(e.target.value.toUpperCase())}
                        className="sr-only"
                      />
                    </div>

                    {/* Color Model Toggle: HEX vs RGB */}
                    <div className="flex items-center bg-slate-950 p-0.5 rounded-lg border border-slate-800 shrink-0">
                      <button
                        type="button"
                        onClick={() => setColorFormat('hex')}
                        className={`px-2 py-1 rounded text-[11px] font-bold transition-all ${
                          colorFormat === 'hex'
                            ? 'bg-emerald-600 text-white'
                            : 'text-slate-400 hover:text-white'
                        }`}
                      >
                        HEX
                      </button>
                      <button
                        type="button"
                        onClick={() => setColorFormat('rgb')}
                        className={`px-2 py-1 rounded text-[11px] font-bold transition-all ${
                          colorFormat === 'rgb'
                            ? 'bg-emerald-600 text-white'
                            : 'text-slate-400 hover:text-white'
                        }`}
                      >
                        RGB
                      </button>
                    </div>

                    {/* Direct Text Input */}
                    <div className="flex-1">
                      <input
                        type="text"
                        value={colorFormat === 'rgb' ? hexToRgb(primaryColor) : primaryColor}
                        onChange={(e) => {
                          const val = e.target.value.trim();
                          if (colorFormat === 'rgb') {
                            setPrimaryColor(rgbToHex(val));
                          } else {
                            const hexVal = val.startsWith('#') ? val : `#${val}`;
                            if (/^#[0-9A-Fa-f]{0,6}$/.test(hexVal)) {
                              setPrimaryColor(hexVal.toUpperCase());
                            }
                          }
                        }}
                        className="w-full bg-slate-950 border border-slate-800 rounded-lg px-2.5 py-1.5 text-xs font-mono font-bold text-white focus:outline-none focus:border-emerald-500"
                        placeholder={colorFormat === 'rgb' ? 'rgb(18, 107, 94)' : '#126B5E'}
                      />
                    </div>

                    {/* Eyedropper Button */}
                    <button
                      type="button"
                      onClick={handlePickEyeDropper}
                      className="p-2 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-300 hover:text-white transition-colors border border-slate-700 shrink-0 flex items-center gap-1 text-xs"
                      title="Hút màu trực tiếp từ màn hình / ảnh (Eyedropper)"
                    >
                      <EyedropperIcon className="w-4 h-4 text-emerald-400" />
                      <span className="hidden sm:inline text-[11px] font-medium">Hút màu</span>
                    </button>

                    {/* Save Color Button */}
                    <button
                      type="button"
                      onClick={handleSaveCurrentColor}
                      className="p-2 rounded-lg bg-emerald-700/60 hover:bg-emerald-600 text-white transition-colors border border-emerald-600/40 shrink-0 flex items-center gap-1 text-xs"
                      title="Lưu mã màu này vào danh sách"
                    >
                      <Plus className="w-3.5 h-3.5" />
                      <span className="hidden sm:inline text-[11px] font-medium">Lưu</span>
                    </button>
                  </div>

                  {/* Saved & Preset Colors */}
                  <div className="space-y-1.5">
                    <span className="text-[11px] text-slate-400 font-medium">Màu đã lưu & Gợi ý phối đẹp:</span>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {Array.from(new Set([...savedColors, ...PRESET_COLORS.map(c => c.hex)])).map((hex) => {
                        const isCurrent = primaryColor.toUpperCase() === hex.toUpperCase();
                        return (
                          <button
                            key={hex}
                            type="button"
                            onClick={() => setPrimaryColor(hex.toUpperCase())}
                            className={`w-6 h-6 rounded-full border transition-transform relative ${
                              isCurrent
                                ? 'scale-110 border-white ring-2 ring-emerald-500 shadow-lg'
                                : 'border-white/20 hover:scale-105'
                            }`}
                            style={{ backgroundColor: hex }}
                            title={hex}
                          >
                            {isCurrent && (
                              <Check className="w-3 h-3 text-white absolute inset-0 m-auto drop-shadow-md" />
                            )}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                </div>
              ) : (
                <div className="text-[11px] text-slate-500 bg-slate-900/40 border border-slate-800/60 p-2.5 rounded-xl italic">
                  Đang tắt: Không chèn màu chủ đạo vào prompt (AI tự phối màu tự nhiên).
                </div>
              )}
            </div>

            {/* Sub-section 3D: Live Prompt Preview */}
            <div className="pt-3 border-t border-slate-800/80 space-y-1.5">
              <div className="flex items-center justify-between text-[11px]">
                <span className="text-slate-400 font-semibold flex items-center gap-1">
                  <FileText className="w-3.5 h-3.5 text-teal-400" />
                  Xem trước câu lệnh AI (Live Prompt Preview):
                </span>
                <span className="text-[10px] text-slate-500 italic">Cập nhật theo bật/tắt</span>
              </div>
              <div className="p-2.5 rounded-xl bg-slate-900/90 border border-slate-800 text-[11px] font-mono text-emerald-300 leading-relaxed break-words shadow-inner">
                {getFullPrompt()}
              </div>
            </div>
          </div>

          {/* Action Generate Button with Total Price */}
          <button
            onClick={handleGenerateImage}
            disabled={imgLoading || !prompt.trim()}
            className="w-full py-4 px-6 rounded-2xl bg-gradient-to-r from-emerald-600 via-teal-600 to-emerald-500 text-white font-bold text-base shadow-xl shadow-emerald-950/60 hover:from-emerald-500 hover:to-teal-500 disabled:opacity-50 disabled:cursor-not-allowed transition-all transform active:scale-[0.99] flex items-center justify-center gap-3 shrink-0"
          >
            {imgLoading ? (
              <>
                <Loader2 className="w-5 h-5 animate-spin text-white" />
                <span>Đang sinh {numImages} ảnh AI...</span>
              </>
            ) : (
              <>
                <Sparkles className="w-5 h-5" />
                <span>
                  Sinh {numImages} Ảnh Infographic AI ({totalPrice.toLocaleString('vi-VN')} đ) 🚀
                </span>
              </>
            )}
          </button>
        </div>

        {/* Right Column: AI Generated Image Main Viewport */}
        <div className="flex-1 bg-slate-950/90 rounded-2xl border border-slate-800/80 shadow-2xl flex flex-col overflow-hidden relative">
          
          {/* Viewport Top Bar */}
          <div className="bg-slate-900/90 border-b border-slate-800 px-6 py-3 flex items-center justify-between shrink-0">
            <div className="flex items-center gap-3">
              <ImageIcon className="w-5 h-5 text-emerald-400" />
              <h2 className="font-semibold text-sm text-slate-200">
                Hiển thị kết quả Infographic
              </h2>
              {generatedImages.length > 0 && (
                <span className="text-xs px-2.5 py-0.5 rounded-full bg-slate-800 text-slate-300 font-medium">
                  {selectedImageIndex + 1} / {generatedImages.length} ảnh
                </span>
              )}
            </div>

            {generatedImages.length > 0 && (
              <div className="flex items-center gap-2">
                {/* View Mode Switcher for Multiple Images */}
                {generatedImages.length > 1 && (
                  <div className="flex items-center bg-slate-800 p-0.5 rounded-lg border border-slate-700 mr-1">
                    <button
                      type="button"
                      onClick={() => setViewMode('grid')}
                      className={`px-2.5 py-1 rounded-md text-xs font-medium flex items-center gap-1.5 transition-all ${
                        viewMode === 'grid' ? 'bg-emerald-600 text-white shadow-sm' : 'text-slate-400 hover:text-slate-200'
                      }`}
                      title="Xem lưới so sánh tất cả các ảnh"
                    >
                      <LayoutGrid className="w-3.5 h-3.5" /> Lưới ({generatedImages.length})
                    </button>
                    <button
                      type="button"
                      onClick={() => setViewMode('focus')}
                      className={`px-2.5 py-1 rounded-md text-xs font-medium flex items-center gap-1.5 transition-all ${
                        viewMode === 'focus' ? 'bg-emerald-600 text-white shadow-sm' : 'text-slate-400 hover:text-slate-200'
                      }`}
                      title="Xem phóng to từng ảnh"
                    >
                      <Maximize2 className="w-3.5 h-3.5" /> Chi tiết
                    </button>
                  </div>
                )}

                {/* Checkerboard toggle button */}
                <button
                  type="button"
                  onClick={() => setShowCheckerboard(prev => !prev)}
                  className={`px-2.5 py-1 rounded-lg border text-xs font-medium flex items-center gap-1.5 transition-all ${
                    showCheckerboard
                      ? 'bg-emerald-600/30 border-emerald-500 text-emerald-300 shadow'
                      : 'bg-slate-800 border-slate-700 text-slate-400 hover:text-slate-200'
                  }`}
                  title="Bật/Tắt nền caro đen trắng để kiểm tra xem phần nào của ảnh là trong suốt"
                >
                  <LayoutGrid className="w-3.5 h-3.5" />
                  <span>{showCheckerboard ? 'Caro: Bật' : 'Kiểm tra nền trong suốt'}</span>
                </button>

                {/* Storage Origin Badge */}
                {isCloudinary ? (
                  <span className="text-xs bg-emerald-950/80 text-emerald-400 border border-emerald-800 px-2.5 py-1 rounded-lg flex items-center gap-1.5 font-medium">
                    <Cloud className="w-3.5 h-3.5" /> Cloudinary CDN
                  </span>
                ) : isLocalBackend ? (
                  <span className="text-xs bg-amber-950/80 text-amber-400 border border-amber-800 px-2.5 py-1 rounded-lg flex items-center gap-1.5 font-medium">
                    <Server className="w-3.5 h-3.5" /> Backend Local File
                  </span>
                ) : null}

                {/* Download All (if multi-image) */}
                {generatedImages.length > 1 && (
                  <button
                    type="button"
                    disabled={downloadingIndex === 'all'}
                    onClick={handleDownloadAll}
                    className="px-3 py-1.5 rounded-lg bg-teal-700 text-white hover:bg-teal-600 disabled:opacity-50 text-xs font-semibold transition-colors flex items-center gap-1.5 shadow-md shadow-emerald-950"
                  >
                    {downloadingIndex === 'all' ? (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    ) : (
                      <Download className="w-3.5 h-3.5" />
                    )}
                    {downloadingIndex === 'all' ? 'Đang tải...' : `Tải tất cả (${generatedImages.length})`}
                  </button>
                )}

                <button
                  type="button"
                  onClick={copyToClipboard}
                  className="px-3 py-1.5 rounded-lg bg-slate-800 text-slate-300 hover:bg-slate-700 text-xs font-medium transition-colors flex items-center gap-1.5"
                >
                  {copied ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                  {copied ? 'Đã sao chép' : 'Copy URL'}
                </button>
                <button
                  type="button"
                  disabled={downloadingIndex === selectedImageIndex}
                  onClick={() => downloadSingleImage(activeImageUrl, `infographic-${selectedImageIndex + 1}.png`, selectedImageIndex)}
                  className="px-3.5 py-1.5 rounded-lg bg-emerald-600 text-white hover:bg-emerald-500 disabled:opacity-50 text-xs font-semibold transition-colors flex items-center gap-1.5 shadow-md shadow-emerald-950"
                >
                  {downloadingIndex === selectedImageIndex ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : (
                    <Download className="w-3.5 h-3.5" />
                  )}
                  {downloadingIndex === selectedImageIndex ? 'Đang tải...' : 'Tải Ảnh Này'}
                </button>
              </div>
            )}
          </div>

          {/* Main Display Area */}
          <div className="flex-1 overflow-auto p-6 flex flex-col items-center justify-center relative bg-[radial-gradient(#1e293b_1px,transparent_1px)] [background-size:24px_24px]">
            
            {imgLoading && (
              <div className="flex flex-col items-center justify-center gap-4 text-center p-8 bg-slate-900/90 border border-slate-800 rounded-2xl shadow-2xl max-w-md z-10 animate-in fade-in zoom-in-95">
                <div className="w-16 h-16 rounded-full bg-emerald-500/10 border border-emerald-500/30 flex items-center justify-center">
                  <Loader2 className="w-8 h-8 text-emerald-400 animate-spin" />
                </div>
                <div>
                  <h3 className="text-lg font-bold text-white">AI đang vẽ {numImages} ảnh Infographic...</h3>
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
                  <p className="text-xs text-rose-400 mt-1 leading-relaxed">{errorMessage}</p>
                </div>
                <button
                  onClick={handleGenerateImage}
                  className="mt-2 px-4 py-2 bg-rose-700 hover:bg-rose-600 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                  Thử lại
                </button>
              </div>
            )}

            {!imgLoading && !errorMessage && generatedImages.length === 0 && (
              <div className="flex flex-col items-center justify-center text-center text-slate-500 p-8 max-w-lg">
                <div className="w-20 h-20 rounded-3xl bg-slate-900 border border-slate-800 flex items-center justify-center mb-6 shadow-inner">
                  <Sparkles className="w-10 h-10 text-slate-600" />
                </div>
                <h3 className="text-lg font-semibold text-slate-300">Sẵn sàng sinh ảnh Infographic</h3>
                <p className="text-sm text-slate-500 mt-2 leading-relaxed">
                  Tùy chỉnh model, tỉ lệ khung, độ phân giải và chất lượng ở cột bên trái, sau đó nhấn nút <strong className="text-emerald-400">Sinh Ảnh Infographic bằng AI</strong>.
                </p>
              </div>
            )}

            {/* CASE 1: Multi-Image Grid View (2 or more images) */}
            {generatedImages.length > 1 && viewMode === 'grid' && !imgLoading && (
              <div className="flex flex-col items-center w-full max-w-6xl space-y-4 animate-in fade-in zoom-in-95">
                <div className={`grid ${generatedImages.length === 2 ? 'grid-cols-2 gap-6' : 'grid-cols-2 gap-4'} w-full`}>
                  {generatedImages.map((imgUrl, idx) => (
                    <div 
                      key={idx}
                      className={`group bg-slate-900/90 rounded-2xl border transition-all duration-200 overflow-hidden flex flex-col shadow-xl ${
                        selectedImageIndex === idx ? 'border-emerald-500 ring-2 ring-emerald-500/30' : 'border-slate-800 hover:border-slate-700'
                      }`}
                    >
                      {/* Card Header */}
                      <div className="px-4 py-2 bg-slate-950/80 border-b border-slate-800 flex items-center justify-between">
                        <span className="text-xs font-bold text-emerald-400 flex items-center gap-1.5">
                          <ImageIcon className="w-3.5 h-3.5" /> Phương án #{idx + 1}
                        </span>
                        <button
                          type="button"
                          onClick={() => {
                            setSelectedImageIndex(idx);
                            setViewMode('focus');
                          }}
                          className="text-[11px] bg-slate-800 hover:bg-slate-700 text-slate-300 px-2 py-0.5 rounded flex items-center gap-1 font-medium transition-colors"
                        >
                          <Maximize2 className="w-3 h-3" /> Xem lớn
                        </button>
                      </div>

                      {/* Card Image */}
                      <div 
                        className={`relative p-2 flex items-center justify-center cursor-pointer overflow-hidden ${checkerboardClass}`}
                        onClick={() => {
                          setSelectedImageIndex(idx);
                          setViewMode('focus');
                        }}
                      >
                        <img
                          src={imgUrl}
                          alt={`Phương án ${idx + 1}`}
                          className="max-h-[52vh] w-auto object-contain rounded-lg transition-transform duration-300 group-hover:scale-[1.02]"
                        />
                      </div>

                      {/* Card Footer Actions */}
                      <div className="p-3 bg-slate-900 border-t border-slate-800/80 flex items-center justify-between">
                        <a
                          href={imgUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="text-xs text-slate-400 hover:text-white flex items-center gap-1"
                        >
                          <ExternalLink className="w-3 h-3" /> Mở ảnh gốc
                        </a>
                        <button
                          type="button"
                          disabled={downloadingIndex === idx}
                          onClick={() => downloadSingleImage(imgUrl, `infographic-${idx + 1}.png`, idx)}
                          className="text-xs bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 text-white px-3 py-1 rounded-lg font-medium flex items-center gap-1 shadow-sm transition-colors"
                        >
                          {downloadingIndex === idx ? (
                            <Loader2 className="w-3 h-3 animate-spin" />
                          ) : (
                            <Download className="w-3 h-3" />
                          )}
                          {downloadingIndex === idx ? 'Đang tải...' : 'Tải về'}
                        </button>
                      </div>
                    </div>
                  ))}
                </div>

                {/* Summary Info Bar */}
                <div className="flex items-center gap-3 text-xs text-slate-400 bg-slate-900/80 px-4 py-2 rounded-xl border border-slate-800">
                  <span className="flex items-center gap-1 text-emerald-400 font-medium">
                    <Check className="w-4 h-4" /> Đã tạo thành công {generatedImages.length} phương án
                  </span>
                  <span>•</span>
                  <span>Model: {selectedModel}</span>
                  <span>•</span>
                  <span>Size: {calculatedSize}</span>
                  <span>•</span>
                  <span>Quality: {selectedQuality}</span>
                </div>
              </div>
            )}

            {/* CASE 2: Focus View (Single enlarged image with Prev/Next and Thumbnails) */}
            {activeImageUrl && (generatedImages.length === 1 || viewMode === 'focus') && !imgLoading && (
              <div className="flex flex-col items-center justify-center max-w-full max-h-full space-y-4 animate-in fade-in zoom-in-95">
                <div className={`relative group rounded-2xl overflow-hidden border border-slate-700 shadow-2xl ${checkerboardClass}`}>
                  <img
                    src={activeImageUrl}
                    alt={`AI Generated Infographic ${selectedImageIndex + 1}`}
                    className="max-h-[66vh] w-auto object-contain rounded-xl shadow-2xl transition-transform duration-300 group-hover:scale-[1.01]"
                  />

                  {/* Previous / Next Arrow Overlays (when multi-image) */}
                  {generatedImages.length > 1 && (
                    <>
                      <button
                        type="button"
                        onClick={() => setSelectedImageIndex(prev => (prev > 0 ? prev - 1 : generatedImages.length - 1))}
                        className="absolute left-3 top-1/2 -translate-y-1/2 w-9 h-9 rounded-full bg-slate-950/70 border border-slate-700 text-white flex items-center justify-center hover:bg-slate-900 transition-all opacity-0 group-hover:opacity-100 shadow-lg"
                        title="Ảnh trước"
                      >
                        <ChevronLeft className="w-5 h-5" />
                      </button>
                      <button
                        type="button"
                        onClick={() => setSelectedImageIndex(prev => (prev < generatedImages.length - 1 ? prev + 1 : 0))}
                        className="absolute right-3 top-1/2 -translate-y-1/2 w-9 h-9 rounded-full bg-slate-950/70 border border-slate-700 text-white flex items-center justify-center hover:bg-slate-900 transition-all opacity-0 group-hover:opacity-100 shadow-lg"
                        title="Ảnh tiếp theo"
                      >
                        <ChevronRight className="w-5 h-5" />
                      </button>
                    </>
                  )}

                  <div className="absolute inset-0 bg-slate-950/40 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center gap-3 backdrop-blur-[2px] pointer-events-none group-hover:pointer-events-auto">
                    <a
                      href={activeImageUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="px-4 py-2.5 rounded-xl bg-white/90 text-slate-950 font-bold text-xs hover:bg-white transition-colors flex items-center gap-1.5 shadow-xl"
                    >
                      <ExternalLink className="w-4 h-4" /> Mở Ảnh Gốc
                    </a>
                    <button
                      type="button"
                      disabled={downloadingIndex === selectedImageIndex}
                      onClick={() => downloadSingleImage(activeImageUrl, `infographic-${selectedImageIndex + 1}.png`, selectedImageIndex)}
                      className="px-4 py-2.5 rounded-xl bg-emerald-600 hover:bg-emerald-500 text-white font-bold text-xs transition-colors flex items-center gap-1.5 shadow-xl disabled:opacity-50"
                    >
                      {downloadingIndex === selectedImageIndex ? (
                        <Loader2 className="w-4 h-4 animate-spin" />
                      ) : (
                        <Download className="w-4 h-4" />
                      )}
                      {downloadingIndex === selectedImageIndex ? 'Đang tải...' : 'Tải Xuống'}
                    </button>
                  </div>
                </div>

                {/* Multiple Images Thumbnails Gallery */}
                {generatedImages.length > 1 && (
                  <div className="flex items-center gap-2.5 bg-slate-900/90 p-2 rounded-2xl border border-slate-800 shadow-xl">
                    {generatedImages.map((imgUrl, idx) => (
                      <button
                        key={idx}
                        onClick={() => setSelectedImageIndex(idx)}
                        className={`relative w-14 h-14 rounded-xl overflow-hidden border-2 transition-all ${
                          selectedImageIndex === idx
                            ? 'border-emerald-500 scale-105 shadow-lg shadow-emerald-950'
                            : 'border-slate-700 opacity-60 hover:opacity-100 hover:border-slate-500'
                        }`}
                      >
                        <img src={imgUrl} alt={`Thumb ${idx + 1}`} className="w-full h-full object-cover" />
                        <span className="absolute bottom-0.5 right-1 text-[9px] font-bold bg-slate-950/80 px-1 rounded text-white">
                          #{idx + 1}
                        </span>
                      </button>
                    ))}
                  </div>
                )}

                {/* Info Bar */}
                <div className="flex items-center gap-3 text-xs text-slate-400 bg-slate-900/80 px-4 py-2 rounded-xl border border-slate-800">
                  <span className="flex items-center gap-1 text-emerald-400 font-medium">
                    <Check className="w-4 h-4" /> Đã sinh thành công
                  </span>
                  <span>•</span>
                  <span>Model: {selectedModel}</span>
                  <span>•</span>
                  <span>Size: {calculatedSize}</span>
                  <span>•</span>
                  <span>Quality: {selectedQuality} ({unitPrice.toLocaleString('vi-VN')}đ)</span>
                  <span>•</span>
                  <span>{selectedBackground === 'transparent' ? 'Nền trong suốt' : 'Nền đục'}</span>
                </div>
              </div>
            )}

          </div>
        </div>

      </div>
    </main>
  );
}
