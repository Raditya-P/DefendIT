export type BrowserEvent =
    | { accept: boolean; text: string; type: 'dialog' }
    | { action: 'close' | 'new' | 'switch'; tab?: string; type: 'tab' }
    | {
          action: 'down' | 'move' | 'up';
          button?: 'left' | 'middle' | 'right';
          clicks?: number;
          modifiers: number;
          type: 'mouse';
          x: number;
          y: number;
      }
    | { code: string; key: string; keyCode: number; modifiers: number; type: 'key' }
    | { deltaX: number; deltaY: number; type: 'wheel'; x: number; y: number }
    | { height?: number; size: string; type: 'viewport'; width?: number }
    | { text: string; type: 'text' }
    | { type: 'ack' | 'back' | 'close' | 'forward' | 'reload' | 'start' }
    | { type: 'navigate'; url: string };

export interface BrowserFrame {
    /** A JPEG in base64. */
    data: string;
    height: number;
    id: number;
    width: number;
}

export type BrowserServerMessage =
    | (BrowserFrame & { type: 'frame' })
    | (BrowserState & { type: 'state' })
    | { message: string; type: 'error' };

export interface BrowserState {
    canControl: boolean;
    dialog?: { default: string; message: string; type: string };
    reason?: string;
    status: BrowserStatus;
    tabs?: BrowserTab[];
    viewport?: { height: number; preset: string; width: number };
}

export type BrowserStatus = 'active' | 'disabled' | 'ended' | 'finished' | 'none' | 'unreachable';

export interface BrowserTab {
    active: boolean;
    crashed: boolean;
    id: string;
    loading: boolean;
    title: string;
    url: string;
}
