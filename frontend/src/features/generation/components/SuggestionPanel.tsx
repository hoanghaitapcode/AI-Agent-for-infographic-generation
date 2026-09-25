import React from 'react';
import { Palette, Type, Image as ImageIcon } from 'lucide-react';

export default function SuggestionPanel({ analysis, onSelectTemplate, onUpdateBrandKit, selectedTemplateId, brandKit }: any) {
  if (!analysis) return null;

  return (
    <div className="flex flex-col gap-6">
      <h2 className="text-xl font-bold">2. AI Đề Xuất</h2>
      
      <div className="p-4 bg-emerald-50 rounded-lg border border-emerald-100">
        <h3 className="font-semibold text-emerald-900 mb-1">Loại Infographic phù hợp: <span className="uppercase">{analysis.suggestedType}</span></h3>
        <p className="text-sm text-emerald-700">{analysis.reasoning}</p>
        <div className="mt-2 text-xs text-emerald-600">Độ tự tin: {(analysis.confidence * 100).toFixed(0)}%</div>
      </div>

      <div className="flex items-center justify-between mb-3">
        <h3 className="font-semibold">Chọn Template</h3>
        <select className="border rounded p-1 text-sm bg-white">
          <option value="all">Tất cả ngành nghề</option>
          <option value="education">Giáo dục</option>
          <option value="marketing">Marketing</option>
          <option value="finance">Tài chính</option>
          <option value="healthcare">Y tế</option>
          <option value="tech">Công nghệ</option>
        </select>
      </div>
      <div>
        <div className="grid grid-cols-2 gap-3">
          {analysis.suggestedTemplates?.map((tpl: any) => (
            <div 
              key={tpl.id} 
              className={`border-2 rounded-lg p-2 cursor-pointer transition-all ${selectedTemplateId === tpl.id ? 'border-emerald-500 bg-emerald-50' : 'border-slate-200 hover:border-emerald-300'}`}
              onClick={() => onSelectTemplate(tpl.id)}
            >
              <img src={`http://localhost:18080${tpl.thumbnailUrl}`} alt={tpl.name} className="w-full h-24 object-cover rounded bg-white" />
              <p className="text-xs text-center mt-2 font-medium">{tpl.name}</p>
            </div>
          ))}
        </div>
      </div>

      <div>
        <h3 className="font-semibold mb-3">Brand Kit & Styling</h3>
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-3">
            <Palette size={16} className="text-slate-500" />
            <input 
              type="color" 
              value={brandKit.primaryColor} 
              onChange={(e) => onUpdateBrandKit({ primaryColor: e.target.value })}
              className="w-8 h-8 rounded cursor-pointer"
            />
            <span className="text-sm">{brandKit.primaryColor}</span>
          </div>
          
          <div className="flex items-center gap-3">
            <Type size={16} className="text-slate-500" />
            <select 
              className="border rounded p-1 text-sm flex-1"
              value={brandKit.fontFamily}
              onChange={(e) => onUpdateBrandKit({ fontFamily: e.target.value })}
            >
              <option value="Noto Sans">Noto Sans</option>
              <option value="Roboto">Roboto</option>
              <option value="Inter">Inter</option>
              <option value="Playfair Display">Playfair Display</option>
            </select>
          </div>

          <div className="flex items-center gap-3">
            <ImageIcon size={16} className="text-slate-500" />
            <button className="border border-dashed border-slate-300 rounded p-1 text-sm flex-1 text-slate-500 hover:bg-slate-50">Upload Logo</button>
          </div>
        </div>
      </div>
    </div>
  );
}
