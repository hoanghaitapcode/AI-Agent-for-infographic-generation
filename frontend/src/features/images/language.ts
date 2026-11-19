/**
 * Language utilities for detecting prompt language and providing synchronized
 * error titles and messages matching user prompt language (Vietnamese vs English).
 */

export function detectPromptLanguage(text?: string | null): "vi" | "en" {
  if (!text || !text.trim()) return "vi";

  // Regex matching Vietnamese diacritics
  const vnRegex = /[àáảãạăằắẳẵặâầấẩẫậèéẻẽẹêềếểễệìíỉĩịòóỏõọôồốổỗộơờớởỡợùúủũụưừứửữựỳýỷỹỵđÀÁẢÃẠĂẰẮẲẴẶÂẦẤẨẪẬÈÉẺẼẸÊỀẾỂỄỆÌÍỈĨỊÒÓỎÕỌÔỒỐỔỖỘƠỜỚỞỠỢÙÚỦŨỤƯỪỨỬỮỰỲÝỶỸỴĐ]/;
  if (vnRegex.test(text)) {
    return "vi";
  }

  // Common unaccented Vietnamese stopwords
  const words = text.toLowerCase().split(/\s+/).map(w => w.replace(/[^a-z0-9]/g, ""));
  const vnWords = new Set(["tao", "anh", "hinh", "quy", "trinh", "cua", "va", "cho", "voi", "trong", "khong", "duoc", "ve", "nguoi", "nay"]);
  let count = 0;
  for (const w of words) {
    if (vnWords.has(w)) {
      count++;
      if (count >= 2) return "vi";
    }
  }

  return "en";
}

export const ERROR_TITLES: Record<"vi" | "en", Record<string, string>> = {
  vi: {
    insufficient_balance: "Số dư tài khoản AI không đủ",
    invalid_api_key: "Khóa API không hợp lệ hoặc đã hết hạn",
    rate_limit_exceeded: "Đã vượt quá hạn mức yêu cầu",
    too_many_jobs: "Số đơn đang chạy vượt quá giới hạn",
    server_draining: "Máy chủ AI đang khởi động lại",
    content_policy_violation: "Mô tả vi phạm chính sách nội dung",
    invalid_size: "Kích thước ảnh không hợp lệ",
    invalid_quality: "Chất lượng ảnh không hợp lệ",
    image_truncated: "Ảnh tham chiếu bị lỗi hoặc cắt cụt",
    invalid_image: "Ảnh tải lên không hợp lệ",
    too_many_images: "Quá số lượng ảnh tham chiếu",
    images_too_large: "Dung lượng ảnh vượt quá giới hạn",
    prompt_too_long: "Mô tả ảnh quá dài (vượt 12.000 token)",
    invalid_request: "Yêu cầu tạo ảnh không hợp lệ",
    provider_unavailable: "Dịch vụ AI tạm thời không khả dụng",
    provider_timeout: "Nhà cung cấp không phản hồi kịp (timeout)",
    failed: "Tạo ảnh thất bại",
    cancelled: "Đã hủy",
  },
  en: {
    insufficient_balance: "Insufficient AI balance",
    invalid_api_key: "Invalid or expired API key",
    rate_limit_exceeded: "Rate limit exceeded",
    too_many_jobs: "Too many concurrent jobs",
    server_draining: "AI server restarting",
    content_policy_violation: "Content policy violation",
    invalid_size: "Invalid image size",
    invalid_quality: "Invalid quality level",
    image_truncated: "Reference image truncated",
    invalid_image: "Invalid reference image",
    too_many_images: "Too many reference images",
    images_too_large: "Images exceed size limit",
    prompt_too_long: "Prompt exceeds token limit",
    invalid_request: "Invalid image request",
    provider_unavailable: "AI service temporarily unavailable",
    provider_timeout: "Provider request timed out",
    failed: "Image generation failed",
    cancelled: "Cancelled",
  },
};

export const ERROR_DESCRIPTIONS: Record<"vi" | "en", Record<string, string>> = {
  vi: {
    insufficient_balance: "Tài khoản AI không đủ số dư để tạo ảnh. Vui lòng nạp thêm hoặc chọn mô hình khác.",
    invalid_api_key: "Khóa API của nhà cung cấp AI không hợp lệ hoặc đã hết hạn.",
    rate_limit_exceeded: "Đã vượt quá giới hạn tần suất yêu cầu (RPM hoặc đơn đồng thời). Vui lòng thử lại sau.",
    too_many_jobs: "Số lượng đơn tạo ảnh đang chạy cùng lúc đã đạt giới hạn tối đa. Vui lòng đợi đơn trước hoàn tất.",
    server_draining: "Máy chủ AI đang khởi động lại (server_draining). Vui lòng thử lại sau ~15 giây.",
    content_policy_violation: "Mô tả của bạn đã bị bộ lọc an toàn nội dung từ chối. Các nguyên nhân phổ biến: từ ngữ bạo lực, nhạy cảm, tên người thật hoặc nhân vật có bản quyền. Vui lòng điều chỉnh lại câu mô tả và thử lại.",
    invalid_size: "Kích thước ảnh không được hỗ trợ bởi mô hình đã chọn.",
    invalid_quality: "Chất lượng ảnh không hợp lệ (chỉ hỗ trợ low, medium, high).",
    image_truncated: "Ảnh tham chiếu bị cắt cụt hoặc không đọc được định dạng.",
    invalid_image: "Ảnh tham chiếu không hợp lệ hoặc bị lỗi.",
    too_many_images: "Số lượng ảnh tham chiếu vượt quá giới hạn cho phép.",
    images_too_large: "Tổng dung lượng ảnh tham chiếu vượt quá giới hạn cho phép.",
    prompt_too_long: "Mô tả ảnh vượt quá giới hạn tối đa 12.000 token.",
    invalid_request: "Yêu cầu tạo ảnh không hợp lệ.",
    provider_unavailable: "Dịch vụ tạo ảnh AI tạm thời không khả dụng. Vui lòng thử lại sau.",
    provider_timeout: "Yêu cầu tạo ảnh quá thời gian chờ (timeout). Vui lòng thử lại với kích thước hoặc độ phân giải nhỏ hơn.",
  },
  en: {
    insufficient_balance: "Insufficient AI balance to generate this image. Please top up or choose another model.",
    invalid_api_key: "The AI provider API key is invalid or has expired.",
    rate_limit_exceeded: "Rate limit exceeded (RPM or concurrent jobs). Please try again later.",
    too_many_jobs: "Too many image generation jobs are running concurrently. Please wait for previous jobs to complete.",
    server_draining: "The AI provider server is restarting (server_draining). Please retry in ~15 seconds.",
    content_policy_violation: "Prompt violates the image provider's safety or content policy.",
    invalid_size: "Image dimensions are not supported by the selected model.",
    invalid_quality: "Invalid image quality (only low, medium, high are supported).",
    image_truncated: "Reference image is truncated or format is unreadable.",
    invalid_image: "Reference image is invalid or corrupt.",
    too_many_images: "Number of reference images exceeds the allowed limit.",
    images_too_large: "Total size of reference images exceeds the allowed limit.",
    prompt_too_long: "Prompt exceeds the maximum limit of 12,000 tokens.",
    invalid_request: "Invalid image generation request.",
    provider_unavailable: "The AI image generation service is temporarily unavailable. Please try again later.",
    provider_timeout: "Image generation request timed out. Please try again with a smaller size or lower quality.",
  },
};

export function getPromptErrorTitle(code: string | undefined, prompt?: string | null, fallbackTitle?: string): string {
  if (!code) return fallbackTitle || "";
  const lang = detectPromptLanguage(prompt);
  return ERROR_TITLES[lang][code] || fallbackTitle || ERROR_TITLES[lang].failed;
}

export function getPromptErrorDescription(code: string | undefined, prompt?: string | null, backendError?: string | null): string {
  const lang = detectPromptLanguage(prompt);
  if (backendError && backendError.trim()) {
    if (lang === "vi") {
      if (/rejected by the content filter|content filter|policy violation/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.vi.content_policy_violation;
      }
      if (/takes longer than|synchronously|POST \/v1\/images\/jobs|async_required|edge timeout/i.test(backendError)) {
        return "Ảnh chất lượng Cao (High) hoặc kích thước lớn cần nhiều thời gian xử lý hơn. Bạn vui lòng thử chọn chất lượng 'Cân bằng' hoặc 'Tiêu chuẩn' để tạo ảnh nhanh hơn nhé.";
      }
      if (/insufficient balance|insufficient_balance|số dư.*không đủ/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.vi.insufficient_balance;
      }
      if (/rate limit|too_many_jobs|quá hạn mức/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.vi.rate_limit_exceeded;
      }
      if (/server_draining|restarting|khởi động lại/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.vi.server_draining;
      }
      if (/timeout|timed out|quá thời gian/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.vi.provider_timeout;
      }
      if (/SQLSTATE|schema|HTTP|status \d+|POST \/|GET \/|json|panic|internal error/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.vi.invalid_request;
      }
    } else {
      if (/takes longer than|synchronously|POST \/v1\/images\/jobs|async_required|edge timeout/i.test(backendError)) {
        return "High quality image generation takes longer than usual. Please select Medium or Low quality for faster results.";
      }
      if (/rejected by the content filter|content filter|policy violation/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.en.content_policy_violation;
      }
      if (/SQLSTATE|schema|HTTP|status \d+|POST \/|GET \/|json|panic|internal error/i.test(backendError)) {
        return ERROR_DESCRIPTIONS.en.invalid_request;
      }
    }
    return backendError;
  }
  if (code && ERROR_DESCRIPTIONS[lang][code]) {
    return ERROR_DESCRIPTIONS[lang][code];
  }
  return "";
}
