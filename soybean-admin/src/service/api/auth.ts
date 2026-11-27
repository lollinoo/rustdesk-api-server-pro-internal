import { request } from '../request';

export function fetchLogin(data: Api.Form.LoginForm | Api.Auth.FactorAnswer) {
  return request<Api.Auth.LoginToken | Api.Auth.LoginChallenge>({ url: '/auth/login', method: 'post', data });
}

export function fetchLogout() {
  return request({ url: '/auth/logout', method: 'post' });
}

export function fetchCaptcha() {
  return request<Api.Auth.Captcha>({ url: '/auth/captcha' });
}

/** Get user info */
export function fetchGetUserInfo() {
  return request<Api.Auth.UserInfo>({ url: '/userinfo' });
}
