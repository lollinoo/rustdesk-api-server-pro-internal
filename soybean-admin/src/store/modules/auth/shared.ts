import { localStg, sessionStg } from '@/utils/storage';

/** Get token */
export function getToken() {
  return sessionStg.get('token') || localStg.get('token') || '';
}

export function storeToken(token: string, remember: boolean) {
  clearAuthStorage();
  (remember ? localStg : sessionStg).set('token', token);
}

/** Clear auth storage */
export function clearAuthStorage() {
  sessionStg.remove('token');
  localStg.remove('token');
  localStg.remove('refreshToken');
}
