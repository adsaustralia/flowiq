export type Rate = { stock: string; rate: number; loadingPercent: number };
export type Line = { column: string; name: string; dimensions: string; stock: string; sides: 'DS' | 'SS'; quantity: number; sqm: number; price: number | null };
export type Preview = { lines: Line[]; missingStocks: string[]; totalPrice: number; startRow: number };
export type Campaign = {
  id: string;
  name: string;
  fileName: string;
  workflow?: 'product';
  status?: 'draft' | 'submitted';
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  revision: number;
  itemCount: number;
  totalPrice: number;
  ready: boolean;
  preview?: Preview;
};
