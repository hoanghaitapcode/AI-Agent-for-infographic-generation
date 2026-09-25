"use client";

import React, { useState } from 'react';
import InputPanel from '@/features/generation/components/InputPanel';
import SuggestionPanel from '@/features/generation/components/SuggestionPanel';
import PreviewCanvas from '@/features/generation/components/PreviewCanvas';
import ExportPanel from '@/features/generation/components/ExportPanel';
import { analyzeContent } from '@/lib/api/analyze';
import { Check } from 'lucide-react';

export default function DemoPage() {
  const [step, setStep] = useState(1);
  const [inputData, setInputData] = useState<any>(null);
  const [analysisResult, setAnalysisResult] = useState<any>(null);
  const [selectedTemplate, setSelectedTemplate] = useState<string>('');
  const [brandKit, setBrandKit] = useState({ primaryColor: '#126B5E', fontFamily: 'Noto Sans' });

  const handleAnalyze = async (data: any) => {
    setInputData(data);
    try {
      const result = await analyzeContent(data);
      setAnalysisResult(result);
      if (result.suggestedTemplates && result.suggestedTemplates.length > 0) {
        setSelectedTemplate(result.suggestedTemplates[0].id);
      }
      setStep(2);
    } catch (err) {
      console.error(err);
      alert('Lỗi phân tích');
    }
  };

  const steps = [
    { num: 1, label: 'Nhập Dữ Liệu' },
    { num: 2, label: 'AI Đề Xuất' },
    { num: 3, label: 'Preview' },
    { num: 4, label: 'Xuất File' }
  ];

  return (
    <main className="min-h-screen flex flex-col bg-slate-50">
      <header className="bg-white border-b px-6 py-4 flex items-center justify-between shadow-sm z-10">
        <div className="flex items-center gap-2">
          <span className="text-2xl font-bold tracking-tight text-slate-800">InfoCraft <span className="text-emerald-600">VI</span></span>
          <span className="bg-emerald-100 text-emerald-800 text-xs px-2 py-1 rounded font-medium ml-4">Demo</span>
        </div>
        <ExportPanel />
      </header>

      <div className="flex-1 flex flex-col overflow-hidden max-w-7xl mx-auto w-full">
        
        {/* Stepper */}
        <div className="flex items-center justify-center py-8">
          {steps.map((s, idx) => (
            <React.Fragment key={s.num}>
              <div 
                className={`flex items-center justify-center w-8 h-8 rounded-full font-bold text-sm ${
                  step >= s.num ? 'bg-emerald-600 text-white' : 'bg-slate-200 text-slate-500'
                }`}
              >
                {step > s.num ? <Check size={16} /> : s.num}
              </div>
              <span className={`ml-2 font-medium text-sm ${step >= s.num ? 'text-emerald-800' : 'text-slate-500'}`}>{s.label}</span>
              {idx < steps.length - 1 && <div className={`w-12 h-1 mx-4 rounded ${step > s.num ? 'bg-emerald-600' : 'bg-slate-200'}`} />}
            </React.Fragment>
          ))}
        </div>

        {/* 2-Panel Layout */}
        <div className="flex-1 flex gap-6 px-6 pb-6 overflow-hidden">
          
          {/* Left Panel (Form / Controls) */}
          <div className="w-2/5 flex flex-col gap-6 overflow-y-auto pr-4">
            <div className={`transition-opacity ${step === 1 ? 'opacity-100' : 'opacity-50'}`}>
              <div className="bg-white p-6 rounded-xl shadow-sm border border-slate-200">
                <InputPanel onAnalyze={handleAnalyze} />
              </div>
            </div>

            {step >= 2 && (
              <div className="bg-white p-6 rounded-xl shadow-sm border border-slate-200 animate-in fade-in slide-in-from-bottom-4">
                <SuggestionPanel 
                  analysis={analysisResult} 
                  selectedTemplateId={selectedTemplate}
                  onSelectTemplate={setSelectedTemplate}
                  brandKit={brandKit}
                  onUpdateBrandKit={(updates: any) => setBrandKit(prev => ({ ...prev, ...updates }))}
                />
                
                <div className="mt-6 flex justify-end">
                  <button 
                    onClick={() => setStep(3)}
                    className="bg-emerald-600 text-white px-6 py-2 rounded font-semibold hover:bg-emerald-700"
                  >
                    Tạo Preview →
                  </button>
                </div>
              </div>
            )}
          </div>

          {/* Right Panel (Preview) */}
          <div className="w-3/5 bg-slate-200 rounded-xl border border-slate-300 shadow-inner flex flex-col overflow-hidden relative">
            {step < 3 ? (
              <div className="flex-1 flex flex-col items-center justify-center text-slate-400">
                <p className="text-lg font-medium">Bản xem trước sẽ hiển thị ở đây</p>
                <p className="text-sm">Vui lòng hoàn thành các bước bên trái</p>
              </div>
            ) : (
              <PreviewCanvas 
                data={inputData}
                templateId={selectedTemplate}
                brandKit={brandKit}
                type={analysisResult?.suggestedType}
              />
            )}
          </div>

        </div>
      </div>
    </main>
  );
}
