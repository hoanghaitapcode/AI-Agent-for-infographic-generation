"use client";

import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import { useTranslations } from "next-intl";
import type { DocumentElement, DocumentSpec, ImageElement, ShapeElement, TextElement } from "../types";
import { updateTextInSpec } from "../adapters/canvasAdapter";
import { renderSpecToCanvas } from "../../data-versions/export/canvasRenderer";
import { CanvasSelectionOverlay } from "./CanvasSelectionOverlay";
import { ImageLayer } from "./layers/ImageLayer";
import { ShapeLayer } from "./layers/ShapeLayer";
import { TextLayer } from "./layers/TextLayer";
import type { CanvasHostProps, CanvasHostRef } from "./types";

export const CanvasHost = forwardRef<CanvasHostRef, CanvasHostProps>(
  (
    {
      spec,
      readOnly = false,
      selectedId: controlledSelectedId,
      onSelectionChange,
      onChange,
      scale = "fit",
      className = "",
      assetBaseUrl = "/api/v1/assets",
    },
    ref
  ) => {
    const t = useTranslations();
    // The caller is the only document owner; local state is limited to gestures.
    const specRef = useRef<DocumentSpec>(spec);
    specRef.current = spec;
    const readOnlyRef = useRef(readOnly);
    readOnlyRef.current = readOnly;

    // Selection state: controlled vs uncontrolled
    const [internalSelectedId, setInternalSelectedId] = useState<string | null>(null);
    const activeSelectedId =
      controlledSelectedId !== undefined ? controlledSelectedId : internalSelectedId;
    const selectedIdRef = useRef<string | null>(activeSelectedId);
    selectedIdRef.current = activeSelectedId;

    // Active text element being edited inline
    const [editingElementId, setEditingElementId] = useState<string | null>(null);
    const [editScope, setEditScope] = useState({ spec, readOnly });
    if (editScope.spec !== spec || editScope.readOnly !== readOnly) {
      setEditScope({ spec, readOnly });
      setEditingElementId(null);
    }

    const containerRef = useRef<HTMLDivElement>(null);
    const svgRef = useRef<SVGSVGElement>(null);

    // Selection change handler
    const handleSelect = useCallback(
      (elementId: string | null) => {
        selectedIdRef.current = elementId;
        if (controlledSelectedId === undefined) {
          setInternalSelectedId(elementId);
        }
        onSelectionChange?.(elementId);
        if (elementId !== editingElementId) {
          setEditingElementId(null);
        }
      },
      [controlledSelectedId, onSelectionChange, editingElementId]
    );

    const selectionDocument = useRef(spec.documentId);
    useEffect(() => {
      const changedDocument = selectionDocument.current !== spec.documentId;
      selectionDocument.current = spec.documentId;
      if (changedDocument || (activeSelectedId !== null && !spec.elements.some(element => element.id === activeSelectedId))) {
        handleSelect(null);
      }
    }, [spec, activeSelectedId, handleSelect]);

    // Text update handler
    const handleTextChange = useCallback(
      (elementId: string, newText: string) => {
        if (readOnlyRef.current || specRef.current !== spec) return;

        const { success, nextSpec } = updateTextInSpec(specRef.current, elementId, newText);
        if (success) {
          onChange?.(nextSpec);
        }
      },
      [spec, onChange]
    );

    // Imperative ref methods
    useImperativeHandle(
      ref,
      () => ({
        getSpec: () => specRef.current,
        getSelection: () => selectedIdRef.current,
        setSelection: (elementId: string | null) => {
          handleSelect(elementId);
        },
        exportToCanvas: async () => {
          return renderSpecToCanvas(specRef.current, { assetBaseUrl });
        },
      }),
      [handleSelect, assetBaseUrl]
    );

    // Canvas background click clears selection
    const handleBackgroundClick = (e: React.MouseEvent<SVGSVGElement>) => {
      if (e.target === svgRef.current || (e.target as HTMLElement).tagName === "rect" && (e.target as HTMLElement).getAttribute("data-canvas-bg") === "true") {
        handleSelect(null);
      }
    };

    // Keyboard listener for Escape to deselect
    useEffect(() => {
      const handleKeyDown = (e: KeyboardEvent) => {
        if (e.key === "Escape") {
          handleSelect(null);
        }
      };

      window.addEventListener("keydown", handleKeyDown);
      return () => {
        window.removeEventListener("keydown", handleKeyDown);
      };
    }, [handleSelect]);

    const canvasWidth = spec?.canvas?.width || 1080;
    const canvasHeight = spec?.canvas?.height || 1440;
    const backgroundColor = spec?.canvas?.backgroundColor || "#FFFFFF";
    const fontFamily = spec?.theme?.fontFamily || "Noto Sans";

    const selectedElement = spec.elements.find((el) => el.id === activeSelectedId);

    // Scale calculation
    const scaleStyle =
      typeof scale === "number"
        ? { transform: `scale(${scale})`, transformOrigin: "top center" }
        : undefined;

    return (
      <div
        ref={containerRef}
        data-testid="canvas-host-container"
        className={`relative flex items-center justify-center overflow-auto p-4 ${className}`}
        style={{ minHeight: "100%" }}
      >
        <div
          className="relative transition-transform duration-150 ease-out shadow-2xl rounded-sm"
          style={{
            width: scale === "fit" ? "100%" : `${canvasWidth}px`,
            maxWidth: `${canvasWidth}px`,
            aspectRatio: `${canvasWidth} / ${canvasHeight}`,
            ...scaleStyle,
          }}
        >
          <svg
            role="group"
            aria-label={t("editor.preview")}
            ref={svgRef}
            viewBox={`0 0 ${canvasWidth} ${canvasHeight}`}
            width="100%"
            height="100%"
            preserveAspectRatio="xMidYMid meet"
            onClick={handleBackgroundClick}
            data-testid="canvas-host-svg"
            className="w-full h-full block select-none overflow-hidden rounded-sm"
            style={{ backgroundColor }}
          >
            {/* Background Rect */}
            <rect
              data-canvas-bg="true"
              x={0}
              y={0}
              width={canvasWidth}
              height={canvasHeight}
              fill={backgroundColor}
            />

            {/* Document Layers (rendered strictly in layer order) */}
            {spec.elements.map((element: DocumentElement) => {
              const isSelected = element.id === activeSelectedId;

              switch (element.kind) {
                case "text":
                  return (
                    <TextLayer
                      key={element.id}
                      element={element as TextElement}
                      themeFontFamily={fontFamily}
                      readOnly={readOnly}
                      isSelected={isSelected}
                      isEditing={editingElementId === element.id}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleSelect(element.id);
                      }}
                      onDoubleClick={(e) => {
                        e.stopPropagation();
                        if (!readOnly && !element.locks.content) {
                          setEditingElementId(element.id);
                        }
                      }}
                      onTextChange={(newText) => handleTextChange(element.id, newText)}
                      onEndEdit={() => setEditingElementId(null)}
                    />
                  );

                case "shape":
                  return (
                    <ShapeLayer
                      key={element.id}
                      element={element as ShapeElement}
                      isSelected={isSelected}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleSelect(element.id);
                      }}
                    />
                  );

                case "image":
                  return (
                    <ImageLayer
                      key={element.id}
                      element={element as ImageElement}
                      assetBaseUrl={assetBaseUrl}
                      isSelected={isSelected}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleSelect(element.id);
                      }}
                    />
                  );

                default:
                  return null;
              }
            })}

            {/* Selection & Transform Overlay */}
            {selectedElement && (
              <CanvasSelectionOverlay
                element={selectedElement}
                readOnly={readOnly}
              />
            )}
          </svg>
        </div>
      </div>
    );
  }
);

CanvasHost.displayName = "CanvasHost";
