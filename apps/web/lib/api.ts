/**
 * API client for Work Match backend.
 * Automatically attaches the access token from sessionStorage
 * and handles 401 → refresh token flow.
 */

const API_URL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8000';

class APIError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
    this.name = 'APIError';
  }
}

async function getAccessToken(): Promise<string | null> {
  if (typeof window === 'undefined') return null;
  return sessionStorage.getItem('access_token');
}

async function refreshAccessToken(): Promise<string | null> {
  try {
    const res = await fetch(`${API_URL}/v1/auth/refresh`, {
      method: 'POST',
      credentials: 'include',
    });
    if (!res.ok) return null;
    const data = await res.json();
    const token = data.access_token;
    sessionStorage.setItem('access_token', token);
    return token;
  } catch {
    return null;
  }
}

async function request<T>(
  path: string,
  options: RequestInit = {},
  retry = true,
): Promise<T> {
  const token = await getAccessToken();
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string>),
  };
  if (token) headers['Authorization'] = `Bearer ${token}`;

  const res = await fetch(`${API_URL}${path}`, {
    ...options,
    headers,
    credentials: 'include',
  });

  if (res.status === 401 && retry) {
    const newToken = await refreshAccessToken();
    if (newToken) {
      return request<T>(path, options, false);
    }
    // Refresh failed — redirect to login
    if (typeof window !== 'undefined') {
      window.location.href = '/auth/login';
    }
    throw new APIError(401, 'SESSION_EXPIRED', 'Session expired');
  }

  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new APIError(res.status, body.error || 'UNKNOWN', body.message || 'Request failed');
  }

  if (res.status === 204) return undefined as T;
  return res.json();
}

// ── Auth ──────────────────────────────────────────────────────────

export const auth = {
  login: (email: string, password: string, totpCode?: string) =>
    request<{ access_token: string; user: User }>('/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password, totp_code: totpCode }),
    }),

  register: (email: string, password: string, role: 'seeker' | 'recruiter', locale = 'ja') =>
    request<{ user_id: string; requires_verification: boolean }>('/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, password, role, locale }),
    }),

  logout: () => request<void>('/v1/auth/logout', { method: 'POST' }),

  refresh: () => request<{ access_token: string }>('/v1/auth/refresh', { method: 'POST' }),
};

// ── Seeker profile ────────────────────────────────────────────────

export const seekers = {
  getMyProfile: () => request<SeekerProfile>('/v1/seekers/me'),

  updateMyProfile: (data: Partial<SeekerProfile>) =>
    request<{ message: string }>('/v1/seekers/me', {
      method: 'PUT',
      body: JSON.stringify(data),
    }),

  uploadDocument: (file: File, docType = 'resume') => {
    const formData = new FormData();
    formData.append('file', file);
    formData.append('doc_type', docType);
    return request<{ document_id: string; parse_status: string }>('/v1/seekers/me/documents', {
      method: 'POST',
      body: formData,
      headers: {},  // Let browser set multipart boundary
    });
  },

  listDocuments: () => request<{ documents: Document[]; total: number }>('/v1/seekers/me/documents'),

  getRecommendations: (limit = 20) =>
    request<{ recommendations: Recommendation[]; total: number }>(
      `/v1/seekers/me/recommendations?limit=${limit}`
    ),
};

// ── Jobs ──────────────────────────────────────────────────────────

export const jobs = {
  search: (params: JobSearchParams) => {
    const qs = new URLSearchParams();
    Object.entries(params).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') qs.set(k, String(v));
    });
    return request<{ jobs: JobPosting[]; total: number; page: number }>(`/v1/jobs/search?${qs}`);
  },

  getById: (id: string) => request<JobPosting>(`/v1/jobs/${id}`),

  create: (data: CreateJobInput) =>
    request<{ job_id: string }>('/v1/jobs', { method: 'POST', body: JSON.stringify(data) }),

  apply: (jobId: string, coverLetter?: string) =>
    request<{ application_id: string }>(`/v1/jobs/${jobId}/apply`, {
      method: 'POST',
      body: JSON.stringify({ cover_letter: coverLetter }),
    }),

  listMyApplications: () =>
    request<{ applications: Application[]; total: number }>('/v1/applications'),
};

// ── Types ─────────────────────────────────────────────────────────

export interface User {
  id: string;
  email: string;
  role: 'seeker' | 'recruiter' | 'admin';
  is_verified: boolean;
  has_totp: boolean;
}

export interface SeekerProfile {
  id: string;
  user_id: string;
  name_kanji?: string;
  name_kana?: string;
  name_romaji?: string;
  phone?: string;
  location_prefecture?: string;
  location_city?: string;
  visa_status?: string;
  is_open_to_work: boolean;
  desired_salary_min?: number;
  desired_salary_max?: number;
  language_scores?: Record<string, string | number>;
  profile_completeness: number;
  experiences?: Experience[];
}

export interface Experience {
  id: string;
  company_name: string;
  title: string;
  title_ja?: string;
  description?: string;
  skills: string[];
  started_at: string;
  ended_at?: string;
  is_current: boolean;
}

export interface JobPosting {
  id: string;
  title: string;
  title_ja?: string;
  description: string;
  company_id: string;
  required_skills: string[];
  preferred_skills: string[];
  location_prefecture?: string;
  location_city?: string;
  is_remote: boolean;
  is_hybrid: boolean;
  salary_min?: number;
  salary_max?: number;
  visa_sponsorship: boolean;
  is_active: boolean;
  created_at: string;
  match_score?: number;
  match_reasons?: string[];
}

export interface Application {
  id: string;
  job_id: string;
  status: string;
  match_score?: number;
  applied_at: string;
}

export interface Recommendation {
  job: JobPosting;
  score: number;
  reasons: string[];
  is_new: boolean;
}

export interface Document {
  id: string;
  filename: string;
  doc_type: string;
  mime_type: string;
  size_bytes: number;
  parse_status: string;
  url: string;
  created_at: string;
}

export interface JobSearchParams {
  q?: string;
  prefecture?: string;
  salary_min?: number;
  salary_max?: number;
  visa_sponsorship?: boolean;
  is_remote?: boolean;
  page?: number;
  per_page?: number;
  sort?: string;
}

export interface CreateJobInput {
  title: string;
  title_ja?: string;
  description: string;
  required_skills?: string[];
  salary_min?: number;
  salary_max?: number;
  is_remote?: boolean;
  visa_sponsorship?: boolean;
}

export { APIError };
