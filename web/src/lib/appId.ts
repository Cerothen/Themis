import { useQuery } from '@tanstack/react-query';
import { api, unwrap } from '../api/client';

export const APP_ID = ['app-id'];

/** The name this server gives the Android app, and the names it gave before. */
export const useAppId = () => useQuery({ queryKey: APP_ID, queryFn: () => unwrap(api.GET('/api/v1/app-id')) });

/** The way Google and Android's tools write a fingerprint. */
export const colons = (hex: string) => hex.toUpperCase().match(/../g)?.join(':') ?? '';
