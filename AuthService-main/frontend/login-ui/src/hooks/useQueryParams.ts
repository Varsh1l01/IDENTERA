'use client';

import { useMemo } from 'react';
import { useSearchParams } from 'next/navigation';
import { QUERY_MODES, type QueryMode } from '@/lib/types';

function parseMode(value: string | null): QueryMode {
  return (QUERY_MODES as readonly string[]).includes(value ?? '') ? (value as QueryMode) : 'login';
}

export function useQueryParams() {
  const searchParams = useSearchParams();

  return useMemo(() => {
    const mode = parseMode(searchParams.get('mode'));
    return {
      appId: searchParams.get('app_id') || '',
      redirectUri: searchParams.get('redirect_uri') || '',
      token: searchParams.get('token') || '',
      codeChallenge: searchParams.get('code_challenge') || '',
      codeChallengeMethod: searchParams.get('code_challenge_method') || 'S256',
      mode,
    };
  }, [searchParams]);
}
