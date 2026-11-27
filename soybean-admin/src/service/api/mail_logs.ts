import { request } from '../request';

export function fetchMailLogList(params: any) {
  return request<Api.System.MailLogList>({ url: '/mail/logs/list', params });
}

export function fetchMailLogInfo(params: { uuid: string }) {
  return request<{ content: string }>({ url: '/mail/logs/info', params });
}
