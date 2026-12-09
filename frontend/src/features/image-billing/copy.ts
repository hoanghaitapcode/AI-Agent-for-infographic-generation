import type { BillingIssue, ImageProvider } from "./model";

export type ImageBillingLabels = {
  source: string;
  platform: string;
  providers: Record<ImageProvider, string>;
  credential: string;
  selectCredential: string;
  unavailableSelection: string;
  manageCredentials: string;
  addCredential: string;
  retry: string;
  platformBilling: string;
  personalBilling: (provider: string, label: string) => string;
  issues: Record<BillingIssue, string>;
  heading: string;
  provider: string;
  keyLabel: string;
  apiKey: string;
  keyHelp: string;
  addAction: string;
  adding: string;
  added: string;
  addFailed: string;
  active: string;
  revoked: string;
  revokeAction: (label: string) => string;
  revokeConfirm: (label: string) => string;
  confirm: string;
  cancel: string;
  revoking: string;
  revokedNotice: string;
  revokeFailed: string;
  noKeys: string;
};

const providerNames: Record<ImageProvider, string> = {
  openai: "OpenAI API",
  gpti2: "GPTi2",
  gemini: "Gemini API",
};

export const imageBillingCopy: Record<"vi" | "en", ImageBillingLabels> = {
  vi: {
    source: "Nguồn phí",
    platform: "GPTi2 mặc định của InfoCraft",
    providers: providerNames,
    credential: "Khóa cá nhân",
    selectCredential: "Chọn một khóa",
    unavailableSelection: "Khóa đã chọn không dùng được",
    manageCredentials: "Quản lý khóa",
    addCredential: "Thêm khóa",
    retry: "Tải lại danh sách khóa",
    platformBilling: "Dùng GPTi2 mặc định của InfoCraft.",
    personalBilling: (provider, label) => `Dùng khóa “${label}”. Chi phí do ${provider} tính.`,
    issues: {
      platformUnavailable: "GPTi2 mặc định hiện không khả dụng. Hãy chọn một nguồn phí khác.",
      credentialsLoading: "Đang tải danh sách khóa…",
      credentialsUnavailable: "Không tải được danh sách khóa. Hãy thử tải lại.",
      missingCredential: "Bạn chưa có khóa đang hoạt động cho nhà cung cấp này.",
      chooseCredential: "Chọn một khóa cá nhân để tiếp tục.",
      unavailableCredential: "Khóa đã chọn không còn sử dụng được. Hãy chọn khóa khác.",
    },
    heading: "Khóa tạo ảnh",
    provider: "Nhà cung cấp",
    keyLabel: "Tên gợi nhớ",
    apiKey: "Khóa API",
    keyHelp: "Nhập khóa API của nhà cung cấp. Khóa sẽ không hiển thị lại sau khi lưu.",
    addAction: "Lưu khóa",
    adding: "Đang lưu khóa…",
    added: "Đã lưu khóa.",
    addFailed: "Không lưu được khóa. Kiểm tra lại khóa API rồi thử lại.",
    active: "Đang hoạt động",
    revoked: "Đã thu hồi",
    revokeAction: label => `Thu hồi khóa “${label}”`,
    revokeConfirm: label => `Thu hồi khóa “${label}”? Job mới sẽ không dùng được khóa này.`,
    confirm: "Thu hồi",
    cancel: "Hủy",
    revoking: "Đang thu hồi…",
    revokedNotice: "Đã thu hồi khóa.",
    revokeFailed: "Không thu hồi được khóa. Hãy thử lại.",
    noKeys: "Chưa có khóa tạo ảnh nào.",
  },
  en: {
    source: "Billing source",
    platform: "InfoCraft default (GPTi2)",
    providers: providerNames,
    credential: "Personal API key",
    selectCredential: "Select a key",
    unavailableSelection: "Selected key is unavailable",
    manageCredentials: "Manage keys",
    addCredential: "Add a key",
    retry: "Reload keys",
    platformBilling: "Uses InfoCraft’s default GPTi2 service.",
    personalBilling: (provider, label) => `Uses “${label}”. Charges are set by ${provider}.`,
    issues: {
      platformUnavailable: "The default GPTi2 service is unavailable. Select another billing source.",
      credentialsLoading: "Loading keys…",
      credentialsUnavailable: "Could not load keys. Try reloading the list.",
      missingCredential: "You do not have an active key for this provider.",
      chooseCredential: "Select a personal key to continue.",
      unavailableCredential: "The selected key is no longer available. Select a different key.",
    },
    heading: "Image API keys",
    provider: "Provider",
    keyLabel: "Label",
    apiKey: "API key",
    keyHelp: "Enter the provider’s API key. It won’t be shown again after saving.",
    addAction: "Save key",
    adding: "Saving key…",
    added: "Key saved.",
    addFailed: "Could not save the key. Check the API key and try again.",
    active: "Active",
    revoked: "Revoked",
    revokeAction: label => `Revoke “${label}”`,
    revokeConfirm: label => `Revoke “${label}”? New jobs won’t be able to use it.`,
    confirm: "Revoke",
    cancel: "Cancel",
    revoking: "Revoking…",
    revokedNotice: "Key revoked.",
    revokeFailed: "Could not revoke the key. Try again.",
    noKeys: "No image API keys yet.",
  },
};
