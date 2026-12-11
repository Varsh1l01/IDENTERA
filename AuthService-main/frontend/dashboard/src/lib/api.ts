'use client';

import axios from 'axios';
import toast from 'react-hot-toast';
import { useAuthStore } from '@/store/auth';

const baseURL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

export const api = axios.create({
  baseURL,
  headers: {
    'Content-Type': 'application/json',
  },
});

api.interceptors.request.use((config) => {
  const token = useAuthStore.getState().accessToken;
  // Keep an Authorization header the caller set explicitly (e.g. the OAuth callback
  // page checking whether a freshly issued token belongs to a developer).
  if (token && !config.headers.Authorization) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

api.interceptors.response.use(
  (response) => response,
  (error) => {
    const status = error?.response?.status;
    // The OAuth callback page handles 401 itself: an end-user token is expected to be
    // rejected by developer endpoints and must not log the developer out.
    const onCallbackPage = typeof window !== 'undefined' && window.location.pathname.startsWith('/auth/callback');
    if (status === 401 && !onCallbackPage) {
      useAuthStore.getState().logoutLocal();
      if (typeof window !== 'undefined' && window.location.pathname !== '/login') {
        toast.error('Session expired. Please sign in again.');
        window.location.href = '/login';
      }
    }
    return Promise.reject(error);
  },
);
