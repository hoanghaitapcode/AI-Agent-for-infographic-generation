import React, { useState } from 'react';
import { Upload, FileText, Link, Table } from 'lucide-react';
import Papa from 'papaparse';

export default function InputPanel({ onAnalyze }: { onAnalyze: (data: any) => void }) {
  const [activeTab, setActiveTab] = useState<'text' | 'csv' | 'url' | 'table'>('text');
  const [content, setContent] = useState('');
  const [url, setUrl] = useState('');
  const [loading, setLoading] = useState(false);

  const handleAnalyze = async () => {
    setLoading(true);
    let payload: { inputType: string; content: string; url?: string } = { inputType: activeTab, content: content };
    if (activeTab === 'url') payload.url = url;
    
    await onAnalyze(payload);
    setLoading(false);
  };

  const handleFileUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) {
      Papa.parse(file, {
        complete: (results) => {
          setContent(JSON.stringify(results.data));
        }
      });
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <h2 className="text-xl font-bold">1. Nhập Dữ Liệu</h2>
      <div className="flex gap-2 border-b pb-2">
        <button onClick={() => setActiveTab('text')} className={`flex items-center gap-2 px-3 py-1 ${activeTab === 'text' ? 'border-b-2 border-emerald-600 font-bold text-emerald-700' : ''}`}><FileText size={16}/> Text</button>
        <button onClick={() => setActiveTab('csv')} className={`flex items-center gap-2 px-3 py-1 ${activeTab === 'csv' ? 'border-b-2 border-emerald-600 font-bold text-emerald-700' : ''}`}><Upload size={16}/> CSV/Excel</button>
        <button onClick={() => setActiveTab('url')} className={`flex items-center gap-2 px-3 py-1 ${activeTab === 'url' ? 'border-b-2 border-emerald-600 font-bold text-emerald-700' : ''}`}><Link size={16}/> Link</button>
        <button onClick={() => setActiveTab('table')} className={`flex items-center gap-2 px-3 py-1 ${activeTab === 'table' ? 'border-b-2 border-emerald-600 font-bold text-emerald-700' : ''}`}><Table size={16}/> Table</button>
      </div>

      {activeTab === 'text' && (
        <textarea 
          className="w-full h-48 p-3 border rounded-md resize-none" 
          placeholder="Nhập nội dung bài viết, dàn ý hoặc thông tin cần tóm tắt..."
          value={content}
          onChange={(e) => setContent(e.target.value)}
        />
      )}
      
      {activeTab === 'csv' && (
        <div className="w-full h-48 border-2 border-dashed rounded-md flex items-center justify-center flex-col gap-2">
          <Upload size={32} className="text-slate-400" />
          <input type="file" accept=".csv" onChange={handleFileUpload} className="text-sm" />
          {content && <span className="text-xs text-emerald-600">File uploaded and parsed!</span>}
        </div>
      )}

      {activeTab === 'url' && (
        <div className="w-full h-48 flex flex-col gap-2">
          <input 
            type="url" 
            className="w-full p-3 border rounded-md" 
            placeholder="https://example.com/article"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <p className="text-xs text-slate-500">Hệ thống sẽ tự động trích xuất nội dung từ link này.</p>
        </div>
      )}

      {activeTab === 'table' && (
        <div className="w-full h-48 border rounded-md flex items-center justify-center bg-slate-50">
          <p className="text-sm text-slate-500">Tính năng bảng đang được phát triển...</p>
        </div>
      )}

      <button 
        className="mt-4 px-4 py-2 bg-emerald-600 text-white rounded-md font-semibold hover:bg-emerald-700 disabled:opacity-50"
        onClick={handleAnalyze}
        disabled={loading || (!content && !url)}
      >
        {loading ? 'Đang phân tích...' : 'Phân tích nội dung →'}
      </button>
    </div>
  );
}
