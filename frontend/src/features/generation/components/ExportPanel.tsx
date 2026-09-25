import React, { useState } from 'react';
import { Download, FileImage, FileType2, FileJson } from 'lucide-react';

export default function ExportPanel() {
  const [exporting, setExporting] = useState('');

  const handleExport = (format: string) => {
    setExporting(format);
    
    // Create a hidden link to trigger download
    const link = document.createElement('a');
    link.href = `http://localhost:18080/api/v1/export?format=${format}`;
    link.download = `infographic.${format}`;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);

    setTimeout(() => {
      setExporting('');
    }, 1000);
  };

  return (
    <div className="flex gap-3">
      <button 
        onClick={() => handleExport('png')}
        disabled={!!exporting}
        className="flex items-center gap-2 bg-emerald-600 text-white px-4 py-2 rounded font-medium hover:bg-emerald-700 disabled:opacity-50"
      >
        <FileImage size={18} /> Xuất PNG
      </button>
      <button 
        onClick={() => handleExport('pdf')}
        disabled={!!exporting}
        className="flex items-center gap-2 bg-white text-emerald-700 border border-emerald-600 px-4 py-2 rounded font-medium hover:bg-emerald-50 disabled:opacity-50"
      >
        <FileType2 size={18} /> Xuất PDF
      </button>
      <button 
        onClick={() => handleExport('svg')}
        disabled={!!exporting}
        className="flex items-center gap-2 bg-slate-100 text-slate-700 border border-slate-300 px-4 py-2 rounded font-medium hover:bg-slate-200 disabled:opacity-50"
      >
        <FileJson size={18} /> Xuất SVG
      </button>
    </div>
  );
}
