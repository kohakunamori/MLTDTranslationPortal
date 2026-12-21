import type { ImageTask } from "./image-types.ts";

export type FetchLike = (
  input: RequestInfo | URL,
  init?: RequestInit,
) => Promise<Response>;

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export interface EditTargetContract {
  kind: "jsonl" | "manifest";
  repo: string;
  ref: string;
  path: string;
  identity_field?: string | null;
}

export interface LineIdentity {
  item_key: string | number;
  source_sha256: string;
  manifest_index?: number;
  identity_field?: string | null;
}

export interface CommitLineEditOptions {
  token: string;
  edit: EditTargetContract;
  line: LineIdentity;
  translation: string | null;
  status?: string | null;
  message?: string;
  fetchImpl?: FetchLike;
}

export interface CommitReceipt {
  sha: string;
  html_url: string;
}

export interface CommitLineEditResult {
  commit: CommitReceipt | null;
  path: string;
  lineNumber: number | null;
  previous: string | null;
  previousStatus: string | null;
  changed: boolean;
}

export interface JsonlEditOptions {
  item_key: string | number;
  source_sha256: string;
  field?: string | null;
  value: string | null;
  identity_field?: string | null;
}

export interface JsonlEditResult {
  text: string;
  lineNumber: number;
  previous: string | null;
}

export interface JsonlRowEditOptions {
  item_key: string | number;
  source_sha256: string;
  identity_field?: string | null;
  translation: string | null;
  status?: string | null;
  autoHumanStage?: boolean;
}

export interface JsonlRowEditResult extends JsonlEditResult {
  previousStatus: string | null;
}

export interface ManifestEditOptions {
  manifest_index: number;
  source_sha256: string;
  field?: string | null;
  value: string | null;
  status?: string | null;
}

export interface ManifestEditResult {
  text: string;
  previous: string | null;
  field: string;
  previousStatus: string | null;
}

export interface VerifyTokenOptions {
  token: string;
  fetchImpl?: FetchLike;
  repo?: string;
}

export interface RepoPermissionStatus {
  name: string;
  visible: boolean;
  permission: "write" | "admin" | "read" | "none";
  status?: number;
}

export interface VerifyTokenResult {
  login: string;
  name: string;
  scopes: string[];
  canPush: boolean;
  repos: string[];
  repo: RepoPermissionStatus | null;
  fineGrained: boolean;
}

export interface RelayCommitOptions extends CommitLineEditOptions {
  endpoint?: string;
}

export interface AiConfig {
  endpoint: string;
  apiKey: string;
  model: string;
  temperature: number;
  systemPrompt: string;
}

export interface AiConfigInput {
  endpoint?: string | number | null;
  apiKey?: string | number | null;
  model?: string | number | null;
  temperature?: string | number | null;
  systemPrompt?: string | number | null;
}

export interface AiTranslationItem {
  source?: string;
  translation?: string;
  current_translation?: string;
  category?: string;
  idol?: {
    name_zh?: string;
    name_ja?: string;
    [key: string]: unknown;
  };
  [key: string]: unknown;
}

export interface CallAiChatOptions {
  prompt?: unknown;
  systemInstruction?: string | null;
  config?: AiConfigInput | null;
  fetchImpl?: FetchLike | null;
  timeoutMs?: number;
}

export interface DraftTranslationOptions {
  item?: AiTranslationItem | null;
  config?: AiConfigInput | null;
  fetchImpl?: FetchLike | null;
  polish?: boolean;
  timeoutMs?: number;
}

export interface DraftTranslationResult {
  text: string;
  prompt: string;
  systemPrompt: string;
}

export interface AiConnectionOptions {
  config?: AiConfigInput | null;
  fetchImpl?: FetchLike | null;
  timeoutMs?: number;
}

export interface AiConnectionResult {
  ok: true;
  model: string;
}

export interface TranslationFormatResult {
  ok: boolean;
  errors: string[];
  warnings: string[];
}

export interface SystemPromptOptions {
  item?: AiTranslationItem | null;
  polish?: boolean;
  category?: string;
}

export interface ImageReviewDecision {
  source_sha256: string;
  status: "not_needed";
  revision: string;
}

export interface ImageReviewDocument {
  schema_version: 1;
  decisions: Record<string, ImageReviewDecision>;
  [key: string]: unknown;
}

export interface ImageReviewTask {
  task_id: string;
  original_sha256: string;
  status?: string;
  base_status?: string;
  has_localized?: boolean;
  review_decision?: ImageReviewDecision | null;
  [key: string]: unknown;
}

export interface ImageReviewCommitOptions {
  repo: string;
  ref: string;
  token: string;
  task: ImageReviewTask;
  expected?: ImageReviewDecision | null;
  decision?: ImageReviewDecision | null;
  fetchImpl?: FetchLike;
}

export interface ImageReviewCommitResult {
  document: ImageReviewDocument;
  previous: ImageReviewDecision | null;
  decision: ImageReviewDecision | null;
  commit: {
    sha: string;
    [key: string]: unknown;
  };
}

export interface ImageSubmissionRecord {
  status: "pending";
  source_sha256: string;
  candidate_sha256: string;
  path: string;
  width: number;
  height: number;
  revision: string;
  submitted_at: string;
  note: string;
}

export interface ImageSubmissionDocument {
  schema_version: 1;
  submissions: Record<string, ImageSubmissionRecord>;
  [key: string]: unknown;
}

export interface ImageSubmissionTask {
  task_id: string;
  original_sha256: string;
  original_url?: string;
  kind?: string;
  status?: string;
  image_layout?: string;
  composition?: ImageTask["composition"];
  width: number;
  height: number;
  submission_record?: ImageSubmissionRecord | null;
  submission?: ImageSubmissionRecord | null;
  submission_url?: string | null;
  [key: string]: unknown;
}

export interface ImageSubmissionCommitOptions {
  repo: string;
  ref: string;
  token: string;
  task: ImageSubmissionTask;
  bytes: Uint8Array;
  note?: string;
  expectedRevision?: string | null;
  fetchImpl?: FetchLike;
  now?: () => string;
  revision?: () => string;
}

export interface ImageSubmissionCommitResult {
  document: ImageSubmissionDocument;
  submission: ImageSubmissionRecord;
  commit: CommitReceipt;
}
