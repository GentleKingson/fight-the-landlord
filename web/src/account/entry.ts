import { createContext } from 'react';

export const OpenAccount = createContext<((initial: string) => void) | null>(null);
