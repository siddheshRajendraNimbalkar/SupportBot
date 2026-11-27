export interface Bot {
  id: string;
  tenant_id?: string;
  name: string;
  description: string;
  status: "pending" | "ready" | "failed";
  created_at: string;
}
export interface BotConfig {
  bot_name: string;
  company_name: string;
  greeting: string;
  tone: string;
  style_notes: string;
  response_rules: string;
  out_of_scope_reply: string;
  escalation_contact: string;
  language: string;
  similarity_threshold: number;
}
export interface DocumentItem {
  id: string;
  filename: string;
  status: "pending" | "processing" | "ready" | "failed";
  error?: string | null;
  created_at: string;
}
export interface ApiKeyItem {
  id: string;
  name: string;
  prefix: string;
  allowed_origins: string[];
  status: "active" | "revoked";
  created_at: string;
}
export interface Conversation {
  id: string;
  session_id: string;
  created_at: string;
  preview?: string;
}
export interface MessageSource {
  filename: string;
  page_no?: number | null;
}
export interface Message {
  id: string;
  role: "system" | "user" | "assistant";
  content: string;
  created_at: string;
  reply_type?: string | null;
  top_score?: number | null;
  sources?: MessageSource[];
}
export interface BotReplyStats {
  answered: number;
  cached: number;
  fallback: number;
  greetings: number;
  unanswered_questions: { question: string; session_id: string; conversation_id: string; created_at: string }[];
}
export interface DashboardOverview {
  bots: Bot[];
  documents: number;
  processing_documents: number;
  api_keys: number;
  conversations: (Conversation & { bot_id: string; bot_name: string })[];
}
