import React, { createContext, useContext, useState, useEffect, useRef } from 'react';
import type { POSPermissions } from '../api/posAccess';
import {
  Product,
  CartItem,
  Order,
  OrderItem,
  HeldOrder,
  StockMovement,
  StockBatchSummary,
  StockSummary,
  Supplier,
  StoreSettings,
  Category,
  UnitItem,
  NoteOption,
} from '../types';
import {
  INITIAL_SETTINGS,
} from '../data/defaultSettings';
import confetti from 'canvas-confetti';
import { DEFAULT_PRODUCT_IMAGE } from '../constants/product';
import {
  createPOSCatalog,
  createPOSProduct,
  deactivatePOSProduct,
  deletePOSCatalog,
  listPOSCategories,
  listPOSProducts,
  listPOSUnits,
  POSApiError,
  POSCatalogItem,
  POSProductRecord,
  updatePOSCatalog,
  updatePOSProduct,
} from '../api/posCatalog';
import {
  cancelPOSStockBatch,
  createPOSSupplier,
  createPOSStockBatch,
  deletePOSSupplier,
  getPOSStockSummary,
  listPOSStockBatches,
  listPOSSuppliers,
  POSStockBatchInput,
  POSStockBatchRecord,
  POSSupplierRecord,
  updatePOSSupplier,
} from '../api/posStock';
import {
  createPOSSale,
  getPOSBillingSummary,
  getPOSAffectedReceivables,
  getPOSHeldSale,
  getPOSSettings,
  listPOSMembers,
  listPOSPaymentHistory,
  listPOSReceivablesPage,
  listPOSSales,
  POSMember,
  POSReceivable,
	POSBillingSummary,
  POSSale,
  POSSettingsRecord,
  savePOSSettings,
  settlePOSAccount,
  voidPOSSale,
} from '../api/posSales';
import {
  CustomerDisplayConnectionStatus,
  customerDisplayWindowFeatures,
  enableHardwareKeyboardMode,
  findSecondaryScreen,
  getPresentationRequestConstructor,
  getScreenDetailsFunction,
  isAndroidDevice,
  ManagedScreenLike,
  PresentationConnectionLike,
} from '../utils/browserHardware';

interface PosContextType {
  permissions: POSPermissions;
  activeTab: 'dashboard' | 'pos' | 'bills' | 'products' | 'stock' | 'reports' | 'settings' | 'customer-display';
  setActiveTab: (tab: 'dashboard' | 'pos' | 'bills' | 'products' | 'stock' | 'reports' | 'settings' | 'customer-display') => void;
  
  // Theme
  theme: 'light' | 'dark';
  setTheme: (theme: 'light' | 'dark') => void;
  toggleTheme: () => void;

  // Settings
  settings: StoreSettings;
  updateSettings: (newSettings: Partial<StoreSettings>, successMessage?: string, remoteScope?: 'all' | 'store' | 'stock' | 'customer-display' | 'printer' | 'tax' | 'local') => Promise<boolean>;
  setHardwareKeyboardMode: (enabled: boolean) => void;
  members: POSMember[];

  // Categories & Units
  categories: Category[];
  addCategory: (category: Omit<Category, 'id'>) => Category;
  updateCategory: (id: string, updated: Partial<Category>) => void;
  deleteCategory: (id: string) => void;

  units: UnitItem[];
  addUnit: (name: string) => UnitItem;
  updateUnit: (id: string, name: string) => void;
  deleteUnit: (id: string) => void;

  // Note Options (ตัวเลือกโน้ต & ส่วนผสม)
  noteOptions: NoteOption[];
  addNoteOption: (note: Omit<NoteOption, 'id'>) => NoteOption;
  updateNoteOption: (id: string, updated: Partial<NoteOption>) => void;
  deleteNoteOption: (id: string) => void;

  // Products
  products: Product[];
  addProduct: (product: Omit<Product, 'id'>) => Promise<boolean>;
  updateProduct: (id: string, updated: Partial<Product>) => Promise<boolean>;
  deleteProduct: (id: string) => void;

  // Cart
  cart: CartItem[];
  addToCart: (product: Product, quantity?: number, note?: string) => void;
  updateCartQuantity: (productId: string, quantity: number) => void;
  updateCartItemNote: (productId: string, note: string) => void;
  removeFromCart: (productId: string) => void;
  clearCart: () => void;
  discount: number;
  discountType: 'amount' | 'percent';
  setDiscount: (amount: number, type?: 'amount' | 'percent') => void;
  cartTotals: {
    itemCount: number;
    subtotal: number;
    discountAmount: number;
    netBeforeVat: number;
    vatAmount: number;
    total: number;
  };

  // Customer Display synchronization helper
  broadcastCustomerDisplay: (data: {
    type: 'CART_UPDATE' | 'PAYMENT_MODAL_STATE' | 'ORDER_COMPLETED' | 'CLEAR_THANK_YOU';
    payload: any;
  }) => void;
  openCustomerDisplayWindow: () => void;
  customerDisplayStatus: CustomerDisplayConnectionStatus;

  // Held Orders
  heldOrders: HeldOrder[];
  heldPagination: { page: number; pageSize: number; total: number; totalPages: number };
  editingHeldOrder: {
    saleIds: string[];
    billingAccountId?: string;
    customerName: string;
    heldNumber: string;
    split: boolean;
    vatRate: number;
    pricesIncludeTax: boolean;
    stockLocation: 'primary' | 'secondary';
    reserved: Record<string, number>;
  } | null;
  refreshHeldOrders: (query?: { page: number; pageSize: number; search: string }) => Promise<void>;
  loadHeldDetails: (accountIds: string[]) => Promise<POSBillingSummary[]>;
  holdCurrentCart: (memberIds: string[], customerNames: string[]) => Promise<boolean>;
  resumeHeldOrder: (heldId: string, saleId?: string) => void;
  deleteHeldOrder: (heldId: string) => void;
  processBatchHeldPayment: (params: {
    heldIds: string[];
    paymentMethod: 'cash' | 'promptpay';
    cashReceived?: number;
    referenceNumber?: string;
    customerNote?: string;
    discountType?: 'amount' | 'percent';
    discountValue?: number;
  }) => Promise<Order | null>;

  // Orders
  orders: Order[];
  processPayment: (params: {
    paymentMethod: 'cash' | 'promptpay';
    cashReceived?: number;
    referenceNumber?: string;
    customerNote?: string;
  }) => Promise<Order | null>;
  refundOrder: (orderId: string, reason?: string) => void;
  cancelOrder: (orderId: string) => void;

  // Stock Management
  stockMovements: StockMovement[];
  stockBatches: StockBatchSummary[];
  stockSummary: StockSummary;
  stockIn: (productId: string, quantity: number, supplierName: string, reason: string, cost?: number) => void;
  stockOut: (productId: string, quantity: number, reason: string) => void;
  adjustStock: (productId: string, newStock: number, reason: string) => void;
  batchStockOperation: (params: {
    type: 'in' | 'out' | 'adjust' | 'transfer';
    stockLocation?: 'primary' | 'secondary';
    sourceStockLocation?: 'primary' | 'secondary';
    destinationStockLocation?: 'primary' | 'secondary';
    items: Array<{
      productId: string;
      quantity: number; // for adjust: target stock count, for in/out: quantity delta
      cost?: number;
      totalValue?: number;
      note?: string;
    }>;
    supplierName?: string;
    supplierId?: string;
    reason: string;
    referenceNo?: string;
    externalReferenceNo?: string;
    discountType?: 'none' | 'amount' | 'percent';
    discountAmountSatang?: number;
    discountRateBps?: number;
  }) => Promise<boolean>;
  cancelStockBatch: (batchId: string, reason: string) => Promise<boolean>;

  // Suppliers
  suppliers: Supplier[];
  addSupplier: (supplier: Omit<Supplier, 'id' | 'productsCount'>) => Promise<boolean>;
  updateSupplier: (id: string, supplier: Partial<Supplier>) => Promise<boolean>;
  deleteSupplier: (id: string) => Promise<boolean>;

  // Receipt Modal State
  selectedOrderForReceipt: Order | null;
  setSelectedOrderForReceipt: (order: Order | null) => void;
  receiptBatch: Order[];
  setReceiptBatch: (orders: Order[]) => void;

  // Audio & Toast Helpers
  playBeep: (type?: 'beep' | 'success' | 'alert' | 'info') => void;
  toast: { message: string; type: 'success' | 'info' | 'error' | 'warning' } | null;
  showToast: (message: string, type?: 'success' | 'info' | 'error' | 'warning') => void;
}

const PosContext = createContext<PosContextType | undefined>(undefined);

// Web Audio API Sound Synthesizer
const playAudioTone = (type: 'beep' | 'success' | 'alert' | 'info' = 'beep') => {
  try {
    const AudioContextClass = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    if (!AudioContextClass) return;
    const ctx = new AudioContextClass();
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();

    osc.connect(gain);
    gain.connect(ctx.destination);

    if (type === 'beep' || type === 'info') {
      osc.type = 'sine';
      osc.frequency.setValueAtTime(880, ctx.currentTime); // A5
      gain.gain.setValueAtTime(0.08, ctx.currentTime);
      gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.08);
      osc.start();
      osc.stop(ctx.currentTime + 0.08);
    } else if (type === 'success') {
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(587.33, ctx.currentTime); // D5
      osc.frequency.setValueAtTime(880, ctx.currentTime + 0.08); // A5
      gain.gain.setValueAtTime(0.12, ctx.currentTime);
      gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.25);
      osc.start();
      osc.stop(ctx.currentTime + 0.25);
    } else if (type === 'alert') {
      osc.type = 'sawtooth';
      osc.frequency.setValueAtTime(330, ctx.currentTime);
      gain.gain.setValueAtTime(0.15, ctx.currentTime);
      gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.2);
      osc.start();
      osc.stop(ctx.currentTime + 0.2);
    }
  } catch (e) {
    console.debug('Audio not supported or blocked:', e);
  }
};

const isPOSEditing = () => {
  if (document.querySelector('[data-pos-editing="true"]')) return true;
  const active = document.activeElement;
  return active instanceof HTMLElement && active.matches('input, textarea, select, [contenteditable="true"]');
};

type POSMainTab = 'dashboard' | 'pos' | 'bills' | 'products' | 'stock' | 'reports' | 'settings' | 'customer-display';
const POS_ACTIVE_TAB_KEY = 'livematch_pos_active_tab';
const POS_MAIN_TABS = new Set<POSMainTab>(['dashboard', 'pos', 'bills', 'products', 'stock', 'reports', 'settings', 'customer-display']);

export const PosProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [activeTab, setActiveTab] = useState<POSMainTab>(() => {
    const saved = localStorage.getItem(POS_ACTIVE_TAB_KEY) as POSMainTab | null;
    return saved && POS_MAIN_TABS.has(saved) ? saved : 'pos';
  });
  const [permissions, setPermissions] = useState<POSPermissions>(() => ({ discounts: true } as POSPermissions));
  
  // Local storage synced states with fallback
  const [settings, setSettings] = useState<StoreSettings>(() => {
    const saved = localStorage.getItem('siampure_settings');
    const local = saved ? JSON.parse(saved) as Partial<StoreSettings> : {};
    return {
      ...INITIAL_SETTINGS,
      printerType: local.printerType === 'thermal_58mm' ? 'thermal_58mm' : 'thermal_80mm',
      autoPrintReceipt: local.autoPrintReceipt ?? INITIAL_SETTINGS.autoPrintReceipt,
      enableSoundEffects: local.enableSoundEffects ?? INITIAL_SETTINGS.enableSoundEffects,
      hardwareKeyboardMode: local.hardwareKeyboardMode ?? INITIAL_SETTINGS.hardwareKeyboardMode,
      theme: local.theme === 'dark' ? 'dark' : 'light',
      cashierName: '',
      currencySymbol: INITIAL_SETTINGS.currencySymbol,
      decimalPlaces: INITIAL_SETTINGS.decimalPlaces,
    };
  });

  const [theme, setThemeState] = useState<'light' | 'dark'>(() => {
    const saved = localStorage.getItem('siampure_theme');
    if (saved === 'dark' || saved === 'light') return saved;
    return 'light';
  });

  useEffect(() => {
    localStorage.setItem(POS_ACTIVE_TAB_KEY, activeTab);
  }, [activeTab]);

  // Catalog data is server-owned. Starting empty prevents demo or stale browser data
  // from being sold when the catalog API is unavailable.
  const [categories, setCategories] = useState<Category[]>([]);

  const [units, setUnits] = useState<UnitItem[]>([]);

  const [noteOptions, setNoteOptions] = useState<NoteOption[]>(() => {
    const saved = localStorage.getItem('siampure_note_options');
    if (!saved) return [];
    try {
      const parsed = JSON.parse(saved) as NoteOption[];
      // Remove the legacy demo notes while preserving notes created on this device.
      return parsed.filter((note) => !/^note-(?:[1-9]|1\d)$/.test(note.id));
    } catch {
      return [];
    }
  });

  const [products, setProducts] = useState<Product[]>([]);

  const [cart, setCart] = useState<CartItem[]>(() => {
    const saved = localStorage.getItem('siampure_cart');
    return saved ? JSON.parse(saved) : [];
  });

  const [discount, setDiscountState] = useState<number>(() => {
    const saved = localStorage.getItem('siampure_discount');
    return saved ? JSON.parse(saved) : 0;
  });
  const [discountType, setDiscountTypeState] = useState<'amount' | 'percent'>(() => {
    const saved = localStorage.getItem('siampure_discount_type');
    return (saved === 'percent' || saved === 'amount') ? saved : 'amount';
  });

  const [heldOrders, setHeldOrders] = useState<HeldOrder[]>([]);
  const [heldPagination, setHeldPagination] = useState({ page: 1, pageSize: 20, total: 0, totalPages: 1 });
  const heldQueryRef = useRef({ page: 1, pageSize: 20, search: '' });
  const [orders, setOrders] = useState<Order[]>([]);
  const [members, setMembers] = useState<POSMember[]>([]);

  const [stockMovements, setStockMovements] = useState<StockMovement[]>([]);
  const [stockBatches, setStockBatches] = useState<StockBatchSummary[]>([]);
  const [stockSummary, setStockSummary] = useState<StockSummary>({
    productCount: 0,
    totalUnits: 0,
    inventoryCostValue: 0,
    inventoryRetailValue: 0,
    lowStockCount: 0,
    outOfStockCount: 0,
    batchCount: 0,
    movementCount: 0,
  });
  const [suppliers, setSuppliers] = useState<Supplier[]>([]);

  const [selectedOrderForReceipt, setSelectedOrderForReceipt] = useState<Order | null>(null);
  const [receiptBatch, setReceiptBatch] = useState<Order[]>([]);
  const [toast, setToast] = useState<{ message: string; type: 'success' | 'info' | 'error' | 'warning' } | null>(null);
  const checkoutAttemptRef = useRef<{ requestId: string; fingerprint: string } | null>(null);
  const checkoutInFlightRef = useRef(false);
  const holdAttemptRef = useRef<{ requestId: string; fingerprint: string } | null>(null);
  const holdInFlightRef = useRef(false);
  const recallInFlightRef = useRef(false);
  const receivableRevisionRef = useRef(0);
  const pendingReceivableAccountsRef = useRef(new Set<string>());
  const [editingHeldOrder, setEditingHeldOrder] = useState<{
    saleIds: string[];
    billingAccountId?: string;
    customerName: string;
    heldNumber: string;
    split: boolean;
    vatRate: number;
    pricesIncludeTax: boolean;
    stockLocation: 'primary' | 'secondary';
    reserved: Record<string, number>;
  } | null>(null);
  const currentPOSActorNameRef = useRef('Admin');

  // Sync to local storage
  useEffect(() => {
    localStorage.setItem('siampure_settings', JSON.stringify({ printerType: settings.printerType, autoPrintReceipt: settings.autoPrintReceipt, enableSoundEffects: settings.enableSoundEffects, hardwareKeyboardMode: settings.hardwareKeyboardMode, theme: settings.theme }));
  }, [settings]);

  useEffect(() => {
    if (!settings.hardwareKeyboardMode) return;
    return enableHardwareKeyboardMode();
  }, [settings.hardwareKeyboardMode]);

  const setHardwareKeyboardMode = (enabled: boolean) => {
    setSettings((current) => ({ ...current, hardwareKeyboardMode: enabled }));
    showToast(enabled ? 'ปิดคีย์บอร์ดบนหน้าจอแล้ว ใช้คีย์บอร์ด USB ได้ทันที' : 'เปิดคีย์บอร์ดบนหน้าจอแล้ว', 'info');
  };

  useEffect(() => {
    localStorage.setItem('siampure_theme', theme);
    if (theme === 'dark') {
      document.documentElement.classList.add('dark');
    } else {
      document.documentElement.classList.remove('dark');
    }
  }, [theme]);

  const setTheme = (newTheme: 'light' | 'dark') => {
    setThemeState(newTheme);
    setSettings((prev) => ({ ...prev, theme: newTheme }));
  };

  const toggleTheme = () => {
    const next = theme === 'dark' ? 'light' : 'dark';
    setTheme(next);
    showToast(`สลับเป็นโหมด${next === 'dark' ? 'มืด (Dark Mode)' : 'สว่าง (White Mode)'}`, 'info');
  };

  useEffect(() => {
    localStorage.removeItem('siampure_categories');
    localStorage.removeItem('siampure_units');
    localStorage.removeItem('siampure_products');
  }, []);

  useEffect(() => {
    localStorage.setItem('siampure_note_options', JSON.stringify(noteOptions));
  }, [noteOptions]);

  const isDisplayCustomerUrl = typeof window !== 'undefined' && (
    window.location.search.includes('display=customer') ||
    window.location.search.includes('display=front') ||
    window.location.search.includes('view=customer-display') ||
    window.location.search.includes('view=customer') ||
    window.location.search.includes('mode=customer')
  );

  useEffect(() => {
    if (!isDisplayCustomerUrl) {
      localStorage.setItem('siampure_cart', JSON.stringify(cart));
    }
  }, [cart, isDisplayCustomerUrl]);

  useEffect(() => {
    if (!isDisplayCustomerUrl) {
      localStorage.setItem('siampure_discount', JSON.stringify(discount));
      localStorage.setItem('siampure_discount_type', discountType);
    }
  }, [discount, discountType, isDisplayCustomerUrl]);

  // Cross-tab / Cross-window state synchronization
  useEffect(() => {
    const handleStorage = (e: StorageEvent) => {
      if (!e.newValue) return;
      try {
        if (e.key === 'siampure_cart') {
          setCart(JSON.parse(e.newValue));
        } else if (e.key === 'siampure_discount') {
          setDiscountState(JSON.parse(e.newValue));
        } else if (e.key === 'siampure_discount_type') {
          if (e.newValue === 'percent' || e.newValue === 'amount') {
            setDiscountTypeState(e.newValue);
          }
        } else if (e.key === 'siampure_settings') {
          setSettings(JSON.parse(e.newValue));
        }
      } catch (err) {
        console.error('Storage sync error:', err);
      }
    };

    window.addEventListener('storage', handleStorage);
    return () => window.removeEventListener('storage', handleStorage);
  }, []);

  const showToast = (message: string, type: 'success' | 'info' | 'error' | 'warning' = 'info') => {
    setToast({ message, type });
    setTimeout(() => {
      setToast(null);
    }, 3500);
  };

  const playBeep = (type: 'beep' | 'success' | 'alert' | 'info' = 'beep') => {
    if (settings.enableSoundEffects) {
      playAudioTone(type);
    }
  };

  const catalogCategory = (item: POSCatalogItem): Category => ({
    id: item.id,
    name: item.name,
    icon: item.icon || 'Package',
    color: item.color || '#EF4444',
  });

  const apiProduct = (item: POSProductRecord, catalog: POSCatalogItem[]): Product => ({
    id: item.id,
    sku: item.sku,
    barcode: item.barcode || '',
    name: item.name,
    category: catalog.find((category) => category.id === item.category)?.id
      || catalog.find((category) => category.name.toLowerCase() === item.category.toLowerCase())?.id
      || item.category,
    price: item.priceSatang / 100,
    cost: (item.costSatang ?? 0) / 100,
    stock: item.saleStockQuantity,
    primaryStock: item.stockQuantity,
    secondaryStock: item.secondaryStockQuantity,
    totalStock: item.totalStockQuantity,
    trackStock: item.trackStock,
    minStockAlert: item.lowStockThreshold,
    unitsPerPack: item.unitsPerPack || 0,
    image: item.imageData || DEFAULT_PRODUCT_IMAGE,
    description: item.description || '',
    unit: item.unit,
    status: item.active ? 'active' : 'inactive',
    isPopular: item.popular,
    noteOptionIds: [],
  });

  const productPayload = (item: Omit<Product, 'id'> | Product) => ({
    sku: item.sku,
    barcode: item.barcode || '',
    category: categories.find((category) => category.id === item.category)?.name || item.category,
    name: item.name,
    priceThb: item.price,
    priceSatang: Math.round(item.price * 100),
    costThb: Math.round(item.cost),
    costSatang: Math.round(item.cost * 100),
    stockQuantity: item.primaryStock ?? item.stock,
    secondaryStockQuantity: item.secondaryStock ?? 0,
    totalStockQuantity: item.totalStock ?? item.stock,
    saleStockQuantity: item.stock,
    trackStock: item.trackStock !== false,
    lowStockThreshold: item.minStockAlert,
    unitsPerPack: item.unitsPerPack || 0,
    active: item.status === 'active',
    popular: Boolean(item.isPopular),
    unit: item.unit,
    imageData: item.image.startsWith('data:image/') || item.image.startsWith('/api/media/mf-') || ('id' in item && item.image === `/api/admin/pos/products/${item.id}/image`) ? item.image : '',
    description: item.description || '',
  });

  const saleItemProduct = (item: POSSale['items'][number]): Product => {
    const current = products.find((product) => product.id === item.productId);
    return current || {
      id: item.productId,
      sku: item.sku,
      name: item.productName,
      category: '',
      price: item.unitPriceSatang / 100,
      cost: (item.unitCostSatang ?? 0) / 100,
      stock: 0,
      primaryStock: 0,
      secondaryStock: 0,
      totalStock: 0,
      trackStock: item.stockTracked !== false,
      minStockAlert: 0,
      image: DEFAULT_PRODUCT_IMAGE,
      unit: 'ชิ้น',
      status: 'inactive',
    };
  };

  const saleToHeldOrder = (sale: POSSale): HeldOrder => ({
    id: sale.id,
    heldNumber: sale.id,
    customerName: sale.buyerName,
    memberId: members.find((member) => member.billingAccountId === sale.billingAccountId)?.id,
    billingAccountId: sale.billingAccountId,
    items: sale.items.map((item) => ({ product: saleItemProduct(item), quantity: item.quantity, note: item.note })),
    subtotal: sale.subtotalSatang / 100,
    discount: sale.discountType === 'percent' ? sale.discountRateBps / 100 : sale.discountSatang / 100,
    discountType: sale.discountType,
    createdAt: sale.createdAt,
    total: sale.totalSatang / 100,
  });

  const saleToOrder = (sale: POSSale): Order => ({
    id: sale.id,
    orderNumber: sale.id,
    items: sale.items.map((item) => ({ productId: item.productId, name: item.productName, sku: item.sku, price: item.unitPriceSatang / 100, cost: (item.unitCostSatang ?? 0) / 100, quantity: item.quantity, total: item.lineTotalSatang / 100, note: item.note })),
    subtotal: sale.subtotalSatang / 100,
    discount: sale.discountSatang / 100,
    discountType: sale.discountType,
    discountRate: sale.discountRateBps / 100,
    vatAmount: sale.vatSatang / 100,
    vatRate: sale.vatRateBps / 100,
    isVatIncluded: sale.pricesIncludeTax,
    total: sale.totalSatang / 100,
    paymentMethod: sale.paymentMethod || 'cash',
    cashReceived: (sale.cashReceivedSatang || 0) / 100,
    change: (sale.changeSatang || 0) / 100,
    status: sale.status === 'void' ? 'cancelled' : 'completed',
    createdAt: sale.createdAt,
    cashierName: sale.createdByName || 'Admin',
    customerNote: sale.buyerName || undefined,
    referenceNumber: sale.referenceNumber,
    paymentId: sale.paymentId,
  });

  const receivableToHeldOrder = (receivable: POSReceivable): HeldOrder => {
	  const posLines = receivable.lines.filter((line) => line.sourceType === 'pos');
	  const sourceSaleIds: string[] = [...new Set<string>(posLines.map((line) => {
		const snapshotSaleId = String(line.snapshot?.saleId || '').trim();
		if (snapshotSaleId) return snapshotSaleId;
		return line.sourceId.startsWith('split:') ? '' : line.sourceId;
	  }).filter(Boolean))];
	  const splitAllocations = posLines.filter((line) => line.snapshot?.splitMode === 'equal').map((line) => ({ saleId: String(line.snapshot?.saleId || line.sourceId), count: Number(line.snapshot?.splitCount || 1), position: Number(line.snapshot?.splitPosition || 1), paidCount: Number(line.snapshot?.splitPaidCount || 0), share: line.amountSatang / 100 }));
	  const posDiscount = posLines.reduce((sum, line) => sum + Number(line.snapshot?.discountSatang || 0), 0) / 100;
	  const posItems = posLines.flatMap<CartItem>((line) => {
		const entries = Array.isArray(line.snapshot?.items) ? line.snapshot.items : [];
		const splitCount = Number(line.snapshot?.splitCount || 0);
		if (entries.length === 0) {
		  return [{
			product: { id: `billing-pos-${line.sourceId}`, sku: '', name: line.label || 'สินค้า POS', category: 'POS', price: line.amountSatang / 100, cost: 0, stock: 0, primaryStock: 0, secondaryStock: 0, totalStock: 0, trackStock: false, minStockAlert: 0, image: DEFAULT_PRODUCT_IMAGE, unit: 'รายการ', status: 'inactive' as const },
			quantity: 1,
			allocatedTotal: line.amountSatang / 100,
		  }];
		}
		const sourceAmounts = entries.map((entry: any) => Number(entry.amountSatang ?? entry.lineTotalSatang ?? 0));
		const sourceTotal = sourceAmounts.reduce((sum, amount) => sum + amount, 0);
		const allocated = sourceAmounts.map((amount) => sourceTotal > 0 ? Math.floor(amount * line.amountSatang / sourceTotal) : 0);
		if (allocated.length > 0) allocated[0] += line.amountSatang - allocated.reduce((sum, amount) => sum + amount, 0);
		return entries.map((entry: any, index: number) => {
		  const quantity = Math.max(1, Number(entry.quantity || 1));
		  const allocatedTotal = allocated[index] / 100;
		  const realProductID = String(entry.productId || '').trim();
		  const catalogProduct = products.find((product) => product.id === realProductID);
		  return {
			product: catalogProduct || { id: realProductID || `billing-pos-${line.sourceId}-${index}`, sku: String(entry.sku || ''), name: String(entry.name || entry.productName || entry.label || line.label || 'สินค้า POS'), category: 'POS', price: Number(entry.unitPriceSatang || (allocatedTotal * 100 / quantity)) / 100, cost: Number(entry.unitCostSatang || 0) / 100, stock: 0, primaryStock: 0, secondaryStock: 0, totalStock: 0, trackStock: Boolean(realProductID), minStockAlert: 0, image: DEFAULT_PRODUCT_IMAGE, unit: String(entry.unit || 'ชิ้น'), status: realProductID ? 'active' as const : 'inactive' as const },
			quantity,
			note: entry.note ? String(entry.note) : undefined,
			allocatedTotal,
			...(line.snapshot?.splitMode === 'equal' && splitCount > 1 ? { splitAllocation: { count: splitCount, position: Number(line.snapshot?.splitPosition || 1), paidCount: Number(line.snapshot?.splitPaidCount || 0), share: line.amountSatang / 100 } } : {}),
		  };
		});
	  });
	  const matchItems = receivable.lines.filter((line) => line.sourceType === 'match').flatMap((line) => {
		const entries = Array.isArray(line.snapshot?.items) ? line.snapshot.items : [];
		const chargeItems = entries.length === 0 ? [{ product: { id: `billing-match-${line.sourceId}`, sku: '', name: line.label, category: '', price: line.amountSatang / 100, cost: 0, stock: 0, primaryStock: 0, secondaryStock: 0, totalStock: 0, trackStock: false, minStockAlert: 0, image: DEFAULT_PRODUCT_IMAGE, unit: 'รายการ', status: 'inactive' as const }, quantity: 1 }] : entries.map((entry: any, index: number) => {
		  const quantity = Math.max(1, Number(entry.quantity || 1));
		  const amountSatang = Number(entry.amountSatang ?? (Number(entry.amountThb || 0) * 100));
		  const unitPriceSatang = Number(entry.unitAmountSatang ?? (quantity > 0 ? amountSatang / quantity : amountSatang));
		  return { product: { id: `billing-match-${line.sourceId}-${index}`, sku: '', name: String(entry.label || line.label), category: 'Match', price: unitPriceSatang / 100, cost: 0, stock: 0, primaryStock: 0, secondaryStock: 0, totalStock: 0, trackStock: false, minStockAlert: 0, image: DEFAULT_PRODUCT_IMAGE, unit: 'รายการ', status: 'inactive' as const }, quantity, note: entry.description || (Array.isArray(entry.details) ? entry.details.map((detail: any) => `${detail.label} ${detail.quantity}`).join(' · ') : undefined) };
		});
		return chargeItems;
	  });
      return {
        id: receivable.billingAccountId,
        heldNumber: `รวม ${receivable.lineCount} รายการ`,
        customerName: receivable.displayName,
        memberId: receivable.memberId,
        billingAccountId: receivable.billingAccountId,
		sourceSaleIds,
        items: [...matchItems, ...posItems],
        subtotal: receivable.totalSatang / 100,
        discount: posDiscount,
        discountType: 'amount' as const,
        note: undefined,
        createdAt: receivable.calculatedAt,
        total: receivable.totalSatang / 100,
        matchTotal: receivable.matchTotalSatang / 100,
        posTotal: receivable.posTotalSatang / 100,
		splitAllocations,
        summaryOnly: receivable.summaryOnly,
        detailVersion: receivable.detailVersion,
      } satisfies HeldOrder;
  };

  const refreshPOSSales = async (options: { includeMembers?: boolean; includeSettings?: boolean; includeReceivables?: boolean; includePayments?: boolean; skipIfEditing?: boolean } = {}) => {
    const revision = receivableRevisionRef.current;
    const [apiMembers, apiSettings, apiReceivables, apiPayments] = await Promise.all([
      options.includeMembers !== false ? listPOSMembers() : Promise.resolve(null),
      options.includeSettings !== false ? getPOSSettings() : Promise.resolve(null),
      options.includeReceivables !== false ? listPOSReceivablesPage(heldQueryRef.current.page, heldQueryRef.current.pageSize, heldQueryRef.current.search) : Promise.resolve(null),
      options.includePayments === true ? listPOSPaymentHistory() : Promise.resolve(null),
    ]);
    if (options.skipIfEditing && isPOSEditing()) return;
    if (apiMembers) setMembers(apiMembers);
    if (apiReceivables && revision === receivableRevisionRef.current) {
      const pageOrders=apiReceivables.items.map(receivableToHeldOrder);
      setHeldOrders(current => pageOrders.map(order => {
        const existing=current.find(item => item.id===order.id);
        return !existing?.summaryOnly && existing?.detailVersion && existing.detailVersion===order.detailVersion ? existing : order;
      }));
      const { page, pageSize, total, totalPages } = apiReceivables;
      setHeldPagination({ page, pageSize, total, totalPages });
    }
    if (apiPayments) setOrders(apiPayments.map((payment) => {
      const items: OrderItem[] = [];
      payment.lines.forEach((line) => {
        const snapshot = line.snapshot || {};
        const snapshotItems = Array.isArray(snapshot.items) ? snapshot.items : [];
        if (snapshotItems.length === 0) {
          items.push({ productId: line.sourceId, name: line.label, sku: '', price: line.amountSatang / 100, cost: 0, quantity: 1, total: line.amountSatang / 100 });
          return;
        }
        snapshotItems.forEach((entry: any, index: number) => {
          const quantity = Number(entry.quantity || 1);
          const amountSatang = Number(entry.amountSatang ?? entry.lineTotalSatang ?? 0);
          items.push({ productId: String(entry.productId || `${line.sourceId}-${index}`), name: String(entry.name || entry.productName || entry.label || line.label), sku: String(entry.sku || ''), price: Number(entry.unitPriceSatang ?? entry.unitAmountSatang ?? (quantity > 0 ? amountSatang / quantity : amountSatang)) / 100, cost: Number(entry.unitCostSatang || 0) / 100, quantity, total: amountSatang / 100, note: entry.note });
        });
      });
      return { id: payment.paymentId, orderNumber: payment.paymentId, items, subtotal: payment.amountSatang / 100, discount: 0, discountType: 'amount' as const, vatAmount: 0, vatRate: 0, isVatIncluded: true, total: payment.amountSatang / 100, paymentMethod: payment.method, cashReceived: (payment.cashReceivedSatang || 0) / 100, change: (payment.changeSatang || 0) / 100, status: 'completed' as const, createdAt: payment.createdAt, cashierName: payment.receivedByName || 'Admin', customerNote: payment.displayName, referenceNumber: payment.referenceNumber, paymentId: payment.paymentId, originSystem: payment.originSystem, matchTotal: payment.matchTotalSatang / 100, posTotal: payment.posTotalSatang / 100, billingLines: payment.lines };
    }));
    if (apiSettings) setSettings((current) => ({
      ...current,
      promptPayId: apiSettings.promptPayId,
      promptPayType: (apiSettings.promptPayType || 'mobile') as StoreSettings['promptPayType'],
      promptPayReceiverName: apiSettings.promptPayReceiverName,
      inheritBookingPromptPay: apiSettings.inheritBookingPromptPay,
      paymentQrImage: apiSettings.paymentQrImage || '',
      logoData: apiSettings.logoData || '',
      navbarTitle: apiSettings.navbarTitle || '',
      navbarIconData: apiSettings.navbarIconData || '',
      customerDisplayTitle: apiSettings.customerDisplayTitle || INITIAL_SETTINGS.customerDisplayTitle,
      customerDisplayHighlight: apiSettings.customerDisplayHighlight || INITIAL_SETTINGS.customerDisplayHighlight,
      customerDisplaySubtitle: apiSettings.customerDisplaySubtitle || INITIAL_SETTINGS.customerDisplaySubtitle,
      customerDisplayCardText: apiSettings.customerDisplayCardText || INITIAL_SETTINGS.customerDisplayCardText,
      customerDisplayCtaText: apiSettings.customerDisplayCtaText || INITIAL_SETTINGS.customerDisplayCtaText,
      defaultLowStock: apiSettings.defaultLowStock,
      secondaryStockEnabled: apiSettings.secondaryStockEnabled,
      primaryStockName: apiSettings.primaryStockName || 'สต็อกหลัก',
      secondaryStockName: apiSettings.secondaryStockName || 'สต็อกที่ 2',
      saleStockLocation: apiSettings.saleStockLocation || 'primary',
      storeName: apiSettings.receiptHeader || current.storeName,
      taxId: apiSettings.storeTaxId || '',
      phone: apiSettings.storePhone || '',
      email: apiSettings.storeEmail || '',
      address: apiSettings.storeAddress || '',
      effectivePromptPayType: apiSettings.effectivePromptPayType,
      effectivePromptPayReceiverName: apiSettings.effectivePromptPayReceiverName,
      effectivePromptPayIdMasked: apiSettings.effectivePromptPayIdMasked,
      effectivePromptPaySource: apiSettings.effectivePromptPaySource,
      effectivePromptPayAvailable: apiSettings.effectivePromptPayAvailable,
      vatEnabled: apiSettings.taxRatePercent > 0,
      vatRate: apiSettings.taxRatePercent,
      vatType: apiSettings.pricesIncludeTax ? 'included' : 'excluded',
      receiptFooterMessage: apiSettings.receiptFooter || current.receiptFooterMessage,
    }));
  };

  const catalogRevisionRef = useRef(0);
  const refreshPOSCatalog = async () => {
    const revision = catalogRevisionRef.current;
    try {
      const [apiCategories, apiUnits] = await Promise.all([listPOSCategories(), listPOSUnits()]);
      const firstPage = await listPOSProducts({ page: 1, pageSize: 100, status: 'all' });
      const allProducts = [...firstPage.items];
      for (let nextPage = 2; nextPage <= firstPage.totalPages; nextPage += 1) {
        const result = await listPOSProducts({ page: nextPage, pageSize: 100, status: 'all' });
        allProducts.push(...result.items);
      }
      setCategories(apiCategories.map(catalogCategory));
      setUnits(apiUnits.map((item) => ({ id: item.id, name: item.name })));
      if (catalogRevisionRef.current === revision) setProducts(allProducts.map((item) => apiProduct(item, apiCategories)));
    } catch (requestError) {
      if (requestError instanceof POSApiError && requestError.status !== 401) {
        showToast(requestError.message, 'error');
      }
    }
  };

  const supplierFromAPI = (item: POSSupplierRecord): Supplier => ({
    id: item.id,
    code: item.code,
    name: item.name,
    contactPerson: item.contactPerson || '',
    phone: item.phone || '',
    email: item.email || '',
    address: item.address || '',
    productsCount: item.productsCount || 0,
  });

  const batchFromAPI = (item: POSStockBatchRecord): StockBatchSummary => {
    const movements = item.items.map((line) => {
      const product = products.find((candidate) => candidate.id === line.productId);
      return {
        id: String(line.id),
        referenceNo: item.name || item.id,
        batchId: item.id,
        productId: line.productId,
        productName: line.productName,
        productSku: line.productSku || product?.sku || '',
        type: item.mode,
        stockLocation: item.stockLocation,
        quantity: line.delta,
        beforeStock: line.balance - line.delta,
        afterStock: line.balance,
        reason: item.note || 'ทำรายการสต็อก',
        supplierName: item.supplierName,
        costPerUnit: (line.unitCostSatang ?? 0) / 100,
        performedBy: item.actorName || 'Admin',
        createdAt: item.createdAt,
        grossTotalValue: (line.grossTotalSatang ?? 0) / 100,
        allocatedDiscountValue: (line.allocatedDiscountSatang ?? 0) / 100,
        netTotalValue: (line.netTotalSatang ?? 0) / 100,
        previousCostPerUnit: (line.previousCostSatang ?? 0) / 100,
        resultingCostPerUnit: (line.resultingCostSatang ?? 0) / 100,
      } satisfies StockMovement;
    });
    return {
      id: item.id,
      referenceNo: item.name || item.id,
      type: item.mode,
      stockLocation: item.stockLocation,
      sourceStockLocation: item.sourceStockLocation,
      destinationStockLocation: item.destinationStockLocation,
      itemsCount: movements.length,
      totalQuantity: movements.reduce((sum, movement) => sum + Math.abs(movement.quantity), 0),
      totalCostValue: (item.totalCostSatang ?? 0) / 100,
      grossTotalValue: (item.grossTotalSatang ?? 0) / 100,
      discountValue: (item.discountSatang ?? 0) / 100,
      netTotalValue: (item.netTotalSatang ?? 0) / 100,
      discountType: item.discountType,
      discountRate: item.discountRateBps / 100,
      reason: item.note || 'ทำรายการสต็อก',
      supplierName: item.supplierName,
      externalReferenceNo: item.externalReferenceNo,
      performedBy: item.actorName || 'Admin',
      createdAt: item.createdAt,
      status: item.status || 'active',
      cancelledAt: item.cancelledAt,
      cancelledByName: item.cancelledByName,
      cancelReason: item.cancelReason,
      canCancel: item.canCancel,
      items: movements,
    };
  };

  const refreshPOSStock = async () => {
    try {
      const [summary, apiBatches, apiSuppliers] = await Promise.all([
        getPOSStockSummary(settings.saleStockLocation),
        listPOSStockBatches(),
        listPOSSuppliers(),
      ]);
      setStockSummary({
        productCount: summary.productCount,
        totalUnits: summary.totalUnits,
        inventoryCostValue: (summary.inventoryCostSatang ?? 0) / 100,
        inventoryRetailValue: summary.inventoryRetailSatang / 100,
        lowStockCount: summary.lowStockCount,
        outOfStockCount: summary.outOfStockCount,
        batchCount: summary.batchCount,
        movementCount: summary.movementCount,
      });
      setStockBatches(apiBatches.map(batchFromAPI));
      setSuppliers(apiSuppliers.map(supplierFromAPI));
    } catch (requestError) {
      if (requestError instanceof POSApiError && requestError.status !== 401) {
        showToast(requestError.message, 'error');
      }
    }
  };

  useEffect(() => {
    const refresh = (event: Event) => {
      const detail = (event as CustomEvent<{ permissions?: Record<string, boolean>; user?: { name?: string } }>).detail;
      const permissions = detail?.permissions;
      if (permissions) setPermissions(permissions as POSPermissions);
      currentPOSActorNameRef.current = detail?.user?.name || 'Admin';
      const tasks: Array<Promise<void>> = [];
      if (!permissions || permissions.sales || permissions.products || permissions.stock) tasks.push(refreshPOSCatalog());
      if (!permissions || permissions.stock) tasks.push(refreshPOSStock());
      if (!permissions || permissions.sales || permissions.bills || permissions.settings) {
        tasks.push(refreshPOSSales({ includeReceivables: false, includePayments: false }));
      }
      void Promise.all(tasks);
    };
    window.addEventListener('livematch:pos-authenticated', refresh);
	return () => {
	  window.removeEventListener('livematch:pos-authenticated', refresh);
	};
  }, []);

  useEffect(() => {
	if (activeTab === 'stock' && permissions.stock) {
	  void refreshPOSStock();
	  return;
	}
	if (activeTab !== 'dashboard') return;
	void refreshPOSSales({
	  includeMembers: false,
	  includeSettings: false,
	  includeReceivables: false,
	  includePayments: true,
	  skipIfEditing: true,
	}).catch(() => undefined);
  }, [activeTab, permissions.stock]);

  const updateSettings = async (newSettings: Partial<StoreSettings>, successMessage = 'บันทึกการตั้งค่าเรียบร้อยแล้ว', remoteScope: 'all' | 'store' | 'stock' | 'customer-display' | 'printer' | 'tax' | 'local' = 'all'): Promise<boolean> => {
    setSettings((prev) => ({ ...prev, ...newSettings }));
    if (newSettings.theme) {
      setThemeState(newSettings.theme);
    }
    if (remoteScope === 'local') {
      showToast(successMessage, 'success');
      return true;
    }
    try {
      const merged = { ...settings, ...newSettings };
      let remoteSettings: Partial<POSSettingsRecord>;
      switch (remoteScope) {
        case 'store':
          remoteSettings = {
            promptPayType: merged.promptPayType || 'mobile', promptPayId: merged.promptPayId, promptPayReceiverName: merged.promptPayReceiverName || '',
            receiptHeader: merged.storeName, logoData: merged.logoData || '', defaultLowStock: merged.defaultLowStock,
            inheritBookingPromptPay: merged.inheritBookingPromptPay !== false, paymentQrImage: merged.paymentQrImage || '',
            storeTaxId: merged.taxId, storePhone: merged.phone, storeEmail: merged.email, storeAddress: merged.address,
            navbarTitle: merged.navbarTitle, navbarIconData: merged.navbarIconData || '',
          };
          break;
        case 'stock':
          remoteSettings = {
            secondaryStockEnabled: merged.secondaryStockEnabled, primaryStockName: merged.primaryStockName,
            secondaryStockName: merged.secondaryStockName, saleStockLocation: merged.saleStockLocation,
          };
          break;
        case 'customer-display':
          remoteSettings = {
            customerDisplayTitle: merged.customerDisplayTitle, customerDisplayHighlight: merged.customerDisplayHighlight,
            customerDisplaySubtitle: merged.customerDisplaySubtitle, customerDisplayCardText: merged.customerDisplayCardText,
            customerDisplayCtaText: merged.customerDisplayCtaText,
          };
          break;
        case 'printer':
          remoteSettings = { receiptFooter: merged.receiptFooterMessage };
          break;
        case 'tax':
          remoteSettings = { taxRatePercent: merged.vatEnabled ? merged.vatRate : 0, pricesIncludeTax: merged.vatType === 'included' };
          break;
        default:
          remoteSettings = {
            promptPayType: merged.promptPayType || 'mobile', promptPayId: merged.promptPayId, promptPayReceiverName: merged.promptPayReceiverName || '',
            receiptHeader: merged.storeName, receiptFooter: merged.receiptFooterMessage, logoData: merged.logoData || '', defaultLowStock: merged.defaultLowStock,
            theme: merged.theme || 'light', language: 'th', taxRatePercent: merged.vatEnabled ? merged.vatRate : 0,
            pricesIncludeTax: merged.vatType === 'included', inheritBookingPromptPay: merged.inheritBookingPromptPay !== false,
            paymentQrImage: merged.paymentQrImage || '', storeTaxId: merged.taxId, storePhone: merged.phone,
            storeEmail: merged.email, storeAddress: merged.address, navbarTitle: merged.navbarTitle,
            navbarIconData: merged.navbarIconData || '', customerDisplayTitle: merged.customerDisplayTitle,
            customerDisplayHighlight: merged.customerDisplayHighlight, customerDisplaySubtitle: merged.customerDisplaySubtitle,
            customerDisplayCardText: merged.customerDisplayCardText, customerDisplayCtaText: merged.customerDisplayCtaText,
            secondaryStockEnabled: merged.secondaryStockEnabled, primaryStockName: merged.primaryStockName,
            secondaryStockName: merged.secondaryStockName, saleStockLocation: merged.saleStockLocation,
          };
      }
      await savePOSSettings(remoteSettings);
      const persisted = await getPOSSettings();
      setSettings((current) => ({
        ...current,
        secondaryStockEnabled: persisted.secondaryStockEnabled,
        primaryStockName: persisted.primaryStockName,
        secondaryStockName: persisted.secondaryStockName,
        saleStockLocation: persisted.saleStockLocation,
        effectivePromptPayType: persisted.effectivePromptPayType,
        effectivePromptPayReceiverName: persisted.effectivePromptPayReceiverName,
        effectivePromptPayIdMasked: persisted.effectivePromptPayIdMasked,
        effectivePromptPaySource: persisted.effectivePromptPaySource,
        effectivePromptPayAvailable: persisted.effectivePromptPayAvailable,
      }));
      showToast(successMessage, 'success');
      return true;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'บันทึกการตั้งค่าไม่สำเร็จ', 'error');
      await refreshPOSSales().catch(() => undefined);
      return false;
    }
  };

  // Categories CRUD
  const addCategory = (catData: Omit<Category, 'id'>): Category => {
    const newCat: Category = {
      ...catData,
      id: catData.name.toLowerCase().replace(/[^a-z0-9]/g, '-') || `cat-${Date.now()}`,
    };
    // Ensure unique id
    if (categories.some((c) => c.id === newCat.id)) {
      newCat.id = `${newCat.id}-${Date.now().toString().slice(-4)}`;
    }
    setCategories((prev) => [...prev, newCat]);
    showToast(`เพิ่มหมวดหมู่ "${newCat.name}" สำเร็จ`, 'success');
    void createPOSCatalog('categories', newCat.name, { icon: newCat.icon, color: newCat.color })
      .then(refreshPOSCatalog)
      .catch((requestError) => {
        showToast(requestError instanceof Error ? requestError.message : 'เพิ่มหมวดหมู่ไม่สำเร็จ', 'error');
        void refreshPOSCatalog();
      });
    return newCat;
  };

  const updateCategory = (id: string, updated: Partial<Category>) => {
    setCategories((prev) =>
      prev.map((c) => (c.id === id ? { ...c, ...updated } : c))
    );
    showToast('อัปเดตหมวดหมู่สำเร็จ', 'success');
    const current = categories.find((category) => category.id === id);
    if (current) {
      const next = { ...current, ...updated };
      void updatePOSCatalog('categories', id, { name: next.name, active: true, icon: next.icon, color: next.color })
        .then(refreshPOSCatalog)
        .catch((requestError) => showToast(requestError instanceof Error ? requestError.message : 'อัปเดตหมวดหมู่ไม่สำเร็จ', 'error'));
    }
  };

  const deleteCategory = (id: string) => {
    const isUsed = products.some((p) => p.category === id);
    if (isUsed) {
      showToast('ไม่สามารถลบหมวดหมู่นี้ได้เนื่องจากมีสินค้าใช้งานอยู่', 'warning');
      return;
    }
    setCategories((prev) => prev.filter((c) => c.id !== id));
    showToast('ลบหมวดหมู่เรียบร้อยแล้ว', 'info');
    void deletePOSCatalog('categories', id)
      .then(refreshPOSCatalog)
      .catch((requestError) => {
        showToast(requestError instanceof Error ? requestError.message : 'ลบหมวดหมู่ไม่สำเร็จ', 'error');
        void refreshPOSCatalog();
      });
  };

  // Units CRUD
  const addUnit = (name: string): UnitItem => {
    const trimmed = name.trim();
    const existing = units.find((u) => u.name.toLowerCase() === trimmed.toLowerCase());
    if (existing) return existing;

    const newUnit: UnitItem = {
      id: `unit-${Date.now()}`,
      name: trimmed,
    };
    setUnits((prev) => [...prev, newUnit]);
    showToast(`เพิ่มหน่วยนับ "${trimmed}" สำเร็จ`, 'success');
    void createPOSCatalog('units', trimmed)
      .then(refreshPOSCatalog)
      .catch((requestError) => {
        showToast(requestError instanceof Error ? requestError.message : 'เพิ่มหน่วยนับไม่สำเร็จ', 'error');
        void refreshPOSCatalog();
      });
    return newUnit;
  };

  const updateUnit = (id: string, name: string) => {
    setUnits((prev) =>
      prev.map((u) => (u.id === id ? { ...u, name: name.trim() } : u))
    );
    showToast('อัปเดตหน่วยนับสำเร็จ', 'success');
    void updatePOSCatalog('units', id, { name: name.trim(), active: true })
      .then(refreshPOSCatalog)
      .catch((requestError) => showToast(requestError instanceof Error ? requestError.message : 'อัปเดตหน่วยนับไม่สำเร็จ', 'error'));
  };

  const deleteUnit = (id: string) => {
    const targetUnit = units.find((u) => u.id === id);
    if (targetUnit && products.some((p) => p.unit === targetUnit.name)) {
      showToast('ไม่สามารถลบหน่วยนี้ได้เนื่องจากมีสินค้าใช้งานอยู่', 'warning');
      return;
    }
    setUnits((prev) => prev.filter((u) => u.id !== id));
    showToast('ลบหน่วยนับเรียบร้อยแล้ว', 'info');
    void deletePOSCatalog('units', id)
      .then(refreshPOSCatalog)
      .catch((requestError) => {
        showToast(requestError instanceof Error ? requestError.message : 'ลบหน่วยนับไม่สำเร็จ', 'error');
        void refreshPOSCatalog();
      });
  };

  // Note Options CRUD (การจัดการโน้ต & ตัวเลือกเพิ่มเติม)
  const addNoteOption = (noteData: Omit<NoteOption, 'id'>): NoteOption => {
    const newNote: NoteOption = {
      ...noteData,
      id: `note-${Date.now()}`,
    };
    setNoteOptions((prev) => [...prev, newNote]);
    showToast(`เพิ่มตัวเลือกโน้ต "${newNote.name}" สำเร็จ`, 'success');
    return newNote;
  };

  const updateNoteOption = (id: string, updated: Partial<NoteOption>) => {
    setNoteOptions((prev) =>
      prev.map((n) => (n.id === id ? { ...n, ...updated } : n))
    );
    showToast('อัปเดตตัวเลือกโน้ตสำเร็จ', 'success');
  };

  const deleteNoteOption = (id: string) => {
    // Also unbind from any products that currently have this noteOptionId
    setProducts((prev) =>
      prev.map((p) => ({
        ...p,
        noteOptionIds: (p.noteOptionIds || []).filter((nid) => nid !== id),
      }))
    );
    setNoteOptions((prev) => prev.filter((n) => n.id !== id));
    showToast('ลบตัวเลือกโน้ตเรียบร้อยแล้ว', 'info');
  };

  // Cart Calculations
  const cartTotals = React.useMemo(() => {
    const itemCount = cart.reduce((sum, item) => sum + item.quantity, 0);
    const subtotal = cart.reduce((sum, item) => sum + item.product.price * item.quantity, 0);
    
    let discountAmount = 0;
    if (discountType === 'percent') {
      discountAmount = Math.round(subtotal * discount) / 100;
    } else {
      discountAmount = discount;
    }
    discountAmount = Math.min(discountAmount, subtotal);

    const netBeforeVat = subtotal - discountAmount;
    let vatAmount = 0;
    let total = netBeforeVat;

    const vatRate = editingHeldOrder?.vatRate ?? (settings.vatEnabled ? settings.vatRate : 0);
    const pricesIncludeTax = editingHeldOrder?.pricesIncludeTax ?? settings.vatType === 'included';
    if (vatRate > 0 && pricesIncludeTax) {
      // VAT is already in price: total = netBeforeVat, VAT = netBeforeVat * 7 / 107
      vatAmount = (netBeforeVat * vatRate) / (100 + vatRate);
      total = netBeforeVat;
    } else if (vatRate > 0) {
      // VAT is added on top
      vatAmount = Math.round(netBeforeVat * vatRate) / 100;
      total = netBeforeVat + vatAmount;
    }

    return {
      itemCount,
      subtotal,
      discountAmount,
      netBeforeVat,
      vatAmount,
      total,
    };
  }, [cart, discount, discountType, settings.vatEnabled, settings.vatRate, settings.vatType, editingHeldOrder]);

  // Customer Display Multi-Layer Synchronization Helper
  const broadcastChannelRef = useRef<BroadcastChannel | null>(null);
  const customerWindowsRef = useRef<Window[]>([]);
  const presentationConnectionRef = useRef<PresentationConnectionLike | null>(null);
  const [customerDisplayStatus, setCustomerDisplayStatus] = useState<CustomerDisplayConnectionStatus>('idle');
  const latestCustomerDisplayStateRef = useRef<any>(null);
  latestCustomerDisplayStateRef.current = { cart, cartTotals, discount, discountType, settings };

  const openCustomerDisplayPopup = (targetScreen?: ManagedScreenLike | null) => {
    const url = `${window.location.origin}${window.location.pathname}?display=customer`;
    const popup = window.open(
      url,
      'siampure_pos_customer_window',
      customerDisplayWindowFeatures(targetScreen)
    );
    if (popup) {
      try {
        (popup as any).__SIAMPURE_INITIAL_STATE__ = latestCustomerDisplayStateRef.current;
        if (!customerWindowsRef.current.includes(popup)) customerWindowsRef.current.push(popup);
        if (targetScreen) {
          popup.moveTo(targetScreen.availLeft, targetScreen.availTop);
          popup.resizeTo(targetScreen.availWidth, targetScreen.availHeight);
        }
        popup.focus();
      } catch {
        // The storage/BroadcastChannel transports will still synchronize the window.
      }
      setCustomerDisplayStatus('connected');
      return true;
    } else {
      setCustomerDisplayStatus('unsupported');
      showToast('เบราว์เซอร์บล็อกหน้าต่างจอลูกค้า กรุณาอนุญาต Pop-up สำหรับเว็บไซต์นี้', 'error');
      return false;
    }
  };

  const heldRefreshRef = useRef<Promise<void> | null>(null);
  const lastHeldRefreshRef = useRef(0);
  const refreshHeldOrders = (query?: { page: number; pageSize: number; search: string }) => {
    const changed = query && JSON.stringify(query) !== JSON.stringify(heldQueryRef.current);
    if (changed) {
      heldQueryRef.current = query;
      receivableRevisionRef.current += 1;
      pendingReceivableAccountsRef.current.clear();
    }
    if (!changed && heldRefreshRef.current) return heldRefreshRef.current;
    if (!changed && Date.now() - lastHeldRefreshRef.current < 1000) return Promise.resolve();
    lastHeldRefreshRef.current = Date.now();
    const refresh = refreshPOSSales({
      includeMembers: false,
      includeSettings: false,
      includeReceivables: true,
      includePayments: false,
      skipIfEditing: true,
    }).finally(() => {
      if (heldRefreshRef.current === refresh) heldRefreshRef.current = null;
    });
    heldRefreshRef.current = refresh;
    return refresh;
  };

  // Function to open standalone Customer Display Window
  const openCustomerDisplayWindow = async () => {
    const url = `${window.location.origin}${window.location.pathname}?display=customer`;
    const isAndroid = isAndroidDevice();
    if (!isAndroid) {
      const getScreenDetails = getScreenDetailsFunction();
      if (getScreenDetails) {
        setCustomerDisplayStatus('connecting');
        try {
          const details = await getScreenDetails();
          const secondaryScreen = findSecondaryScreen(details);
          if (secondaryScreen) {
            if (openCustomerDisplayPopup(secondaryScreen)) {
              showToast(`เปิดจอลูกค้าบนจอที่สอง${secondaryScreen.label ? ` (${secondaryScreen.label})` : ''} แล้ว`, 'success');
            }
            return;
          }
          setCustomerDisplayStatus('unsupported');
          showToast('เครื่องตรวจพบเพียง 1 จอหรือกำลังใช้โหมด Duplicate กรุณาตั้งค่าจอเป็น Extend แล้วกดใหม่', 'error');
          return;
        } catch (error) {
          const errorName = error instanceof DOMException ? error.name : '';
          if (errorName === 'NotAllowedError') {
            setCustomerDisplayStatus('unsupported');
            showToast('กรุณาอนุญาตสิทธิ์ Window management เพื่อให้ POS ย้ายหน้าจอลูกค้าไปจอที่สอง', 'warning');
            return;
          }
          // Older desktop Chromium builds can still use Presentation or popup fallback.
        }
      } else if ('isExtended' in window.screen && !(window.screen as Screen & { isExtended?: boolean }).isExtended) {
        setCustomerDisplayStatus('unsupported');
        showToast('ระบบปฏิบัติการกำลังรายงานจอเดียว (Duplicate) กรุณาเปลี่ยนเป็น Extend ก่อน', 'error');
        return;
      }
    }
    const PresentationRequestConstructor = getPresentationRequestConstructor();
    if (!PresentationRequestConstructor) {
      setCustomerDisplayStatus('unsupported');
      if (isAndroid) {
        showToast('Chrome บนเครื่อง POS ไม่ได้เชื่อมต่อจอหน้าของเครื่อง กรุณาเปิด POS ผ่านแอป iMin Customer Display ที่รองรับจอคู่', 'error');
        return;
      }
      showToast('เบราว์เซอร์นี้ไม่รองรับ Presentation API กำลังเปิดหน้าต่างจอลูกค้าแทน', 'warning');
      openCustomerDisplayPopup();
      return;
    }

    if (presentationConnectionRef.current?.state === 'connected') {
      presentationConnectionRef.current.send(JSON.stringify({ type: 'CART_UPDATE', payload: latestCustomerDisplayStateRef.current }));
      showToast('จอลูกค้าเชื่อมต่ออยู่แล้ว', 'info');
      return;
    }

    setCustomerDisplayStatus('connecting');
    try {
      const request = new PresentationRequestConstructor(url);
      if (request.getAvailability) {
        try {
          const availability = await request.getAvailability();
          if (!availability.value) {
            setCustomerDisplayStatus('unsupported');
            if (isAndroid) {
              showToast('ไม่พบจอหน้าของเครื่อง iMin ใน Chrome กรุณาใช้แอป POS ที่เชื่อม Android secondary display', 'error');
              return;
            }
            showToast('ไม่พบจอที่ Presentation API มองเห็น กำลังเปิดหน้าต่างจอลูกค้าแทน', 'warning');
            openCustomerDisplayPopup();
            return;
          }
        } catch {
          // Some Chromium builds expose Presentation API but not availability monitoring.
        }
      }
      const connection = await request.start();
      presentationConnectionRef.current = connection;
      setCustomerDisplayStatus('connected');
      const disconnect = () => {
        if (presentationConnectionRef.current === connection) presentationConnectionRef.current = null;
        setCustomerDisplayStatus('idle');
      };
      connection.addEventListener('close', disconnect);
      connection.addEventListener('terminate', disconnect);
      connection.addEventListener('message', (event) => {
        const raw = (event as MessageEvent).data;
        try {
          const message = typeof raw === 'string' ? JSON.parse(raw) : raw;
          if (message?.type === 'REQUEST_CURRENT_STATE' || message?.type === 'CUSTOMER_DISPLAY_MOUNTED') {
            connection.send(JSON.stringify({ type: 'CART_UPDATE', payload: latestCustomerDisplayStateRef.current }));
          }
        } catch {
          // Ignore malformed messages from an unrelated presentation receiver.
        }
      });
      connection.send(JSON.stringify({ type: 'CART_UPDATE', payload: latestCustomerDisplayStateRef.current }));
      showToast('เชื่อมต่อจอลูกค้าแล้ว', 'success');
    } catch (error) {
      const errorName = error instanceof DOMException ? error.name : '';
      if (['AbortError', 'NotAllowedError', 'NotFoundError'].includes(errorName)) {
        setCustomerDisplayStatus('idle');
        showToast('ยกเลิกการเลือกจอลูกค้า', 'info');
        return;
      }
      setCustomerDisplayStatus('unsupported');
      if (isAndroid) {
        showToast('เปิดจอหน้า iMin ไม่สำเร็จ ต้องเชื่อมผ่าน Android Presentation ภายในแอป POS', 'error');
        return;
      }
      showToast('ไม่พบจอที่ Presentation API ใช้งานได้ กำลังเปิดหน้าต่างจอลูกค้าแทน', 'warning');
      openCustomerDisplayPopup();
    }
  };

  useEffect(() => () => {
    try {
      presentationConnectionRef.current?.close();
    } catch {
      // Connection may already be closed by the receiving display.
    }
  }, []);

  // BroadcastChannel Handshake
  useEffect(() => {
    if (typeof window !== 'undefined' && 'BroadcastChannel' in window) {
      try {
        const bc = new BroadcastChannel('siampure_pos_customer_display');
        bc.onmessage = (event) => {
          if (event.data?.type === 'REQUEST_CURRENT_STATE' || event.data?.type === 'CUSTOMER_DISPLAY_MOUNTED') {
            // Respond with current cart state
            bc.postMessage({
              type: 'CART_UPDATE',
              payload: latestCustomerDisplayStateRef.current,
            });
          }
        };
        broadcastChannelRef.current = bc;
      } catch (e) {
        console.warn('BroadcastChannel error:', e);
      }
    }
    return () => {
      const channel = broadcastChannelRef.current;
      broadcastChannelRef.current = null;
      if (channel) {
        try {
          channel.close();
        } catch (e) {
          // ignore
        }
      }
    };
  }, []);

  // Window postMessage listener (Solves Chrome iframe partition isolation)
  useEffect(() => {
    const handleWindowMessage = (event: MessageEvent) => {
      if (!event.data || typeof event.data !== 'object') return;
      const { type } = event.data;

      if (type === 'REQUEST_CURRENT_STATE' || type === 'CUSTOMER_DISPLAY_MOUNTED') {
        const payload = {
          cart,
          cartTotals,
          discount,
          discountType,
          settings,
        };

        if (event.source && 'postMessage' in event.source) {
          try {
            (event.source as Window).postMessage(
              {
                type: 'CART_UPDATE',
                payload,
              },
              '*'
            );
          } catch (e) {
            // ignore
          }
        }

        if (event.source && typeof (event.source as Window).closed !== 'undefined') {
          const win = event.source as Window;
          if (!customerWindowsRef.current.includes(win)) {
            customerWindowsRef.current.push(win);
          }
        }
      }
    };

    window.addEventListener('message', handleWindowMessage);
    return () => window.removeEventListener('message', handleWindowMessage);
  }, [cart, cartTotals, discount, discountType, settings]);

  const broadcastCustomerDisplay = (data: {
    type: 'CART_UPDATE' | 'PAYMENT_MODAL_STATE' | 'ORDER_COMPLETED' | 'CLEAR_THANK_YOU';
    payload: any;
  }) => {
    try {
      // 1. BroadcastChannel for cross-tab/cross-window
      try {
        broadcastChannelRef.current?.postMessage(data);
      } catch {
        // Other display transports must still receive this update.
      }
      // 2. CustomEvent for same-window component listeners
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('siampure_customer_event', { detail: data }));
      }
      // 3. LocalStorage for fallback storage event
      if (typeof localStorage !== 'undefined') {
        try {
          localStorage.setItem('siampure_customer_payment_event', JSON.stringify({
            type: data.type,
            ...data.payload,
            _timestamp: Date.now(),
          }));
        } catch {
          // Storage may be unavailable or full.
        }
      }
      // 4. Direct window postMessage to all tracked customer popups
      customerWindowsRef.current = customerWindowsRef.current.filter((w) => {
        try {
          return !w.closed;
        } catch {
          return false;
        }
      });
      customerWindowsRef.current.forEach((w) => {
        try {
          w.postMessage(data, '*');
          (w as any).__SIAMPURE_LATEST_STATE__ = data;
        } catch (e) {
          // ignore
        }
      });
      // 5. Presentation API connection for a true secondary display.
      if (presentationConnectionRef.current?.state === 'connected') {
        presentationConnectionRef.current.send(JSON.stringify(data));
      }
    } catch (e) {
      console.warn('BroadcastCustomerDisplay error:', e);
    }
  };

  // Products CRUD
  const addProduct = async (productData: Omit<Product, 'id'>) => {
    try {
      await createPOSProduct(productPayload(productData));
      await refreshPOSCatalog();
      showToast(`เพิ่มสินค้า "${productData.name}" สำเร็จ`, 'success');
      playBeep('success');
      return true;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'เพิ่มสินค้าไม่สำเร็จ', 'error');
      await refreshPOSCatalog();
      return false;
    }
  };

  const updateProduct = async (id: string, updated: Partial<Product>) => {
    const current = products.find((product) => product.id === id);
    if (!current) {
      showToast('ไม่พบสินค้าที่ต้องการแก้ไข กรุณารีเฟรชแล้วลองใหม่', 'error');
      return false;
    }
    try {
      await updatePOSProduct(id, productPayload({ ...current, ...updated }));
      await refreshPOSCatalog();
      showToast('อัปเดตข้อมูลสินค้าสำเร็จ', 'success');
      return true;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'อัปเดตสินค้าไม่สำเร็จ', 'error');
      await refreshPOSCatalog();
      return false;
    }
  };

  const deleteProduct = (id: string) => {
    setProducts((prev) => prev.filter((p) => p.id !== id));
    showToast('ลบสินค้าออกจากระบบแล้ว', 'info');
    void deactivatePOSProduct(id)
      .then(refreshPOSCatalog)
      .catch((requestError) => {
        showToast(requestError instanceof Error ? requestError.message : 'ปิดการขายสินค้าไม่สำเร็จ', 'error');
        void refreshPOSCatalog();
      });
  };

  const withSaleStockDelta = (product: Product, delta: number): Product => {
    if (!product.trackStock) return product;
    if (settings.saleStockLocation === 'secondary') {
      const secondaryStock = Math.max(0, product.secondaryStock + delta);
      return { ...product, secondaryStock, totalStock: product.primaryStock + secondaryStock, stock: secondaryStock };
    }
    const primaryStock = Math.max(0, product.primaryStock + delta);
    return { ...product, primaryStock, totalStock: primaryStock + product.secondaryStock, stock: primaryStock };
  };

  // Cart operations
  const addToCart = (product: Product, quantity = 1, note = '') => {
    if (holdInFlightRef.current || checkoutInFlightRef.current) return;
    if (editingHeldOrder) {
      const previous = cart.find(item => item.product.id === product.id)?.product;
      const stock = editingHeldOrder.stockLocation === 'secondary' ? product.secondaryStock : product.primaryStock;
      product = { ...product, ...(previous ? { price: previous.price, cost: previous.cost, name: previous.name } : {}), stock: stock + (editingHeldOrder.reserved[product.id] || 0) };
    }
    if (product.trackStock && product.stock <= 0) {
      showToast(`สินค้า "${product.name}" หมดสต็อกแล้ว!`, 'error');
      playBeep('alert');
      return;
    }

    setCart((prevCart) => {
      const existingIndex = prevCart.findIndex(
        (item) => item.product.id === product.id && (item.note || '') === (note || '')
      );

      if (existingIndex > -1) {
        const newQty = prevCart[existingIndex].quantity + quantity;
        if (product.trackStock && newQty > product.stock) {
          showToast(`สินค้าในสต็อกมีเพียง ${product.stock} ${product.unit}`, 'warning');
          return prevCart;
        }
        return prevCart.map((item, index) => index === existingIndex ? { ...item, quantity: newQty } : item);
      } else {
        return [...prevCart, { product, quantity, note }];
      }
    });

    playBeep('beep');
    showToast(`เพิ่ม "${product.name}" ลงตะกร้าแล้ว`, 'info');
  };

  const updateCartQuantity = (productId: string, quantity: number) => {
    if (holdInFlightRef.current || checkoutInFlightRef.current) return;
    if (quantity <= 0) {
      removeFromCart(productId);
      return;
    }

    setCart((prevCart) =>
      prevCart.map((item) => {
        if (item.product.id === productId) {
          if (item.product.trackStock && quantity > item.product.stock) {
            showToast(`สต็อกไม่เพียงพอ (คงเหลือ ${item.product.stock})`, 'warning');
            return item;
          }
          return { ...item, quantity };
        }
        return item;
      })
    );
    playBeep('beep');
  };

  const updateCartItemNote = (productId: string, note: string) => {
    if (holdInFlightRef.current || checkoutInFlightRef.current) return;
    setCart((prevCart) =>
      prevCart.map((item) =>
        item.product.id === productId ? { ...item, note } : item
      )
    );
  };

  const removeFromCart = (productId: string) => {
    if (holdInFlightRef.current || checkoutInFlightRef.current) return;
    setCart((prevCart) => prevCart.filter((item) => item.product.id !== productId));
    playBeep('alert');
  };

  const resetCart = () => {
    setCart([]);
    setDiscountState(0);
    setEditingHeldOrder(null);
    holdAttemptRef.current = null;
  };
  const clearCart = () => {
    if (!holdInFlightRef.current && !checkoutInFlightRef.current) resetCart();
  };

  const setDiscount = (amount: number, type: 'amount' | 'percent' = 'amount') => {
    if (holdInFlightRef.current || checkoutInFlightRef.current) return;
    setDiscountState(amount);
    setDiscountTypeState(type);
  };

  // Real-time broadcast cart & totals to Customer Display
  useEffect(() => {
    broadcastCustomerDisplay({
      type: 'CART_UPDATE',
      payload: {
        cart,
        cartTotals,
        discount,
        discountType,
      },
    });
  }, [cart, cartTotals, discount, discountType]);

  // Held Orders (พักยอดบิล)
  const applyStockBalances = (balances: { id: string; primaryStock: number; secondaryStock: number }[]) => {
    catalogRevisionRef.current += 1;
    const byId = new Map(balances.map(balance => [balance.id, balance]));
    setProducts(current => current.map(product => {
      const balance = byId.get(product.id);
      if (!balance) return product;
      return { ...product, primaryStock: balance.primaryStock, secondaryStock: balance.secondaryStock,
        totalStock: balance.primaryStock + balance.secondaryStock,
        stock: settings.secondaryStockEnabled && settings.saleStockLocation === 'secondary' ? balance.secondaryStock : balance.primaryStock };
    }));
  };

  const refreshAffectedReceivables = async (accountIds: string[]): Promise<POSBillingSummary[]> => {
    for (const id of accountIds.filter(Boolean)) pendingReceivableAccountsRef.current.add(id);
    const revision = ++receivableRevisionRef.current;
    const ids = [...pendingReceivableAccountsRef.current];
    if (!ids.length) return [];
    const batches: string[][] = [];
    for (let start = 0; start < ids.length; start += 50) batches.push(ids.slice(start, start + 50));
    const results = (await Promise.all(batches.map(getPOSAffectedReceivables))).flat();
    if (revision !== receivableRevisionRef.current) return results.filter(summary=>accountIds.includes(summary.billingAccountId));
    const changes = new Map<string, HeldOrder | null>();
    for (const summary of results) {
      const lines = summary.lines || [];
      changes.set(summary.billingAccountId, lines.length === 0 ? null : receivableToHeldOrder({ ...summary, lines, lineCount: lines.length, calculatedAt: summary.calculatedAt || new Date().toISOString() }));
      pendingReceivableAccountsRef.current.delete(summary.billingAccountId);
    }
    setHeldOrders(current => {
      const merged = current.filter(order => !changes.has(order.id));
      const currentIds = new Set(current.map(order => order.id));
      const query = heldQueryRef.current;
      for (const order of changes.values()) if (order && (currentIds.has(order.id) || (query.page === 1 && !query.search))) merged.push(order);
      return merged.sort((a,b) => (a.customerName || '').localeCompare(b.customerName || '', 'th')).slice(0,query.pageSize);
    });
    return results.filter(summary=>accountIds.includes(summary.billingAccountId));
  };

  const holdCurrentCart = async (memberIds: string[], customerNames: string[]): Promise<boolean> => {
    if (holdInFlightRef.current || checkoutInFlightRef.current) return false;
    if (cart.length === 0) {
      showToast('ไม่มีสินค้าในตะกร้าสำหรับพักยอด', 'warning');
      return false;
    }
    const editedOrder = editingHeldOrder;
    if (!editedOrder && memberIds.length === 0) {
      showToast('กรุณาเลือกสมาชิกจากระบบ', 'warning');
      return false;
    }
	const isSplit = !editedOrder && memberIds.length > 1;
    const input = {
        action: 'hold' as const, buyerType: editedOrder ? 'anonymous' as const : 'member' as const, buyerId: editedOrder ? undefined : isSplit ? undefined : memberIds[0],
		buyerIds: isSplit ? memberIds : undefined, splitMode: isSplit ? 'equal' : 'none',
        discountType, discountAmountSatang: discountType === 'amount' ? Math.round(discount * 100) : 0,
        discountRateBps: discountType === 'percent' ? Math.round(discount * 100) : 0,
        expectedTotalSatang: Math.round(cartTotals.total * 100),
        replaceSaleIds: editedOrder?.saleIds || [],
        items: cart.map((item) => ({ productId: item.product.id, quantity: item.quantity, note: item.note })),
      };
    const fingerprint = JSON.stringify(input);
    const previous = holdAttemptRef.current;
    if (previous && previous.fingerprint !== fingerprint) { showToast('กรุณายืนยันรายการพักยอดเดิมอีกครั้งก่อนเปลี่ยนข้อมูล', 'warning'); return false; }
    const attempt = previous || { requestId: crypto.randomUUID(), fingerprint };
    holdAttemptRef.current = attempt;
    holdInFlightRef.current = true;
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 20000);
    try {
      const result = await createPOSSale({ ...input, splitMode: isSplit ? 'equal' : 'none', requestId: attempt.requestId }, controller.signal);
      if (!result.saleId || result.status !== 'open') throw new Error('ยังไม่ได้รับการยืนยันว่าบิลถูกพัก กรุณาลองรายการเดิม');
      if (result.stockBalances) applyStockBalances(result.stockBalances);
      else void refreshPOSCatalog().catch(() => undefined);
      resetCart();
      const heldFor = editedOrder?.customerName || customerNames[0];
      showToast(`${isSplit ? `พักยอดแบบหาร ${memberIds.length} คน` : `พักบิลของ ${heldFor}`} เรียบร้อยแล้ว (${result.saleId})`, 'success');
      const accountIds = result.affectedAccountIds || [result.billingAccountId || editedOrder?.billingAccountId || ''];
      void refreshAffectedReceivables(accountIds).catch(() => undefined);
      try { playBeep('success'); } catch { /* the sale is committed */ }
      return true;
    } catch (requestError) {
      if (requestError instanceof POSApiError && requestError.status >= 400 && requestError.status < 500 && requestError.status !== 408 && !previous) holdAttemptRef.current = null;
      showToast(requestError instanceof Error ? requestError.message : 'พักยอดไม่สำเร็จ', 'error');
      return false;
    } finally {
      window.clearTimeout(timeout);
      holdInFlightRef.current = false;
    }
  };

  const resumeHeldOrder = (heldId: string, requestedSaleId?: string) => {
    const found = heldOrders.find((h) => h.id === heldId);
    if (!found || recallInFlightRef.current) return;
    const saleId = requestedSaleId || (found.sourceSaleIds?.length === 1 ? found.sourceSaleIds[0] : '');
    if (!saleId || !found.sourceSaleIds?.includes(saleId)) { showToast('กรุณาเลือกบิล POS ที่ต้องการแก้ไข', 'warning'); return; }
	if (found.splitAllocations?.some((split) => split.saleId === saleId && split.paidCount > 0)) {
	  showToast('ดึงบิลหารกลับไม่ได้ เพราะมีสมาชิกบางคนชำระแล้ว กรุณาคืนเงินให้ครบก่อนแก้ไขทั้งชุด', 'error');
	  return;
	}
    if (cart.length > 0 && !window.confirm('มีสินค้าอยู่ในตะกร้า ต้องการแทนที่ด้วยรายการพักยอดนี้หรือไม่?')) return;
    recallInFlightRef.current = true;
    void (async () => {
      try {
		const sale = await getPOSHeldSale(saleId);
        const reserved: Record<string, number> = {};
        for (const item of sale.items) if (item.stockTracked) reserved[item.productId] = (reserved[item.productId] || 0) + item.quantity;
        const editableItems: CartItem[] = sale.items.map(item => {
          const catalog = products.find(product => product.id === item.productId);
          const stock = catalog ? (sale.stockLocation === 'secondary' ? catalog.secondaryStock : catalog.primaryStock) : 0;
          const product: Product = { ...(catalog || { id: item.productId, sku: item.sku, category: 'POS', primaryStock: 0, secondaryStock: 0, totalStock: 0, minStockAlert: 0, image: DEFAULT_PRODUCT_IMAGE, unit: 'ชิ้น', status: 'inactive' as const }), name: item.productName, price: item.unitPriceSatang / 100, cost: (item.unitCostSatang || 0) / 100, stock: stock + (reserved[item.productId] || 0), trackStock: catalog?.trackStock ?? !!item.stockTracked };
          return { product, quantity: item.quantity, note: item.note };
        });
        if (!editableItems.length || editableItems.some(item => !item.product.id)) throw new Error('บิลนี้มีรายการสินค้าที่ไม่สามารถแก้ไขได้');
		setEditingHeldOrder({
		  saleIds: [sale.id],
		  billingAccountId: sale.billingAccountId || found.billingAccountId,
		  customerName: sale.buyerName || found.customerName || 'ไม่ระบุชื่อ',
		  heldNumber: sale.id,
          split: sale.splitMode === 'equal', vatRate: sale.vatRateBps / 100, pricesIncludeTax: sale.pricesIncludeTax, stockLocation: sale.stockLocation, reserved,
		});
		setCart(editableItems); setDiscountState(sale.discountType === 'percent' ? sale.discountRateBps / 100 : sale.discountSatang / 100); setDiscountTypeState(sale.discountType); setActiveTab('pos');
		holdAttemptRef.current = null;
		showToast(`เปิดบิล ${found.heldNumber} เพื่อแก้ไขแล้ว สต็อกยังคงถูกจองไว้จนกว่าจะบันทึก`, 'success');
      } catch (requestError) { showToast(requestError instanceof Error ? requestError.message : 'เรียกบิลไม่สำเร็จ', 'error'); }
      finally { recallInFlightRef.current = false; }
    })();
  };

  const deleteHeldOrder = (heldId: string) => {
	const found = heldOrders.find((item) => item.id === heldId);
	const saleIds = found?.sourceSaleIds || [];
	if (saleIds.length === 0) { showToast('ค่าสนามจาก Match ต้องจัดการที่ระบบ Match', 'warning'); return; }
	void Promise.all(saleIds.map((id) => voidPOSSale(id, 'ยกเลิกรายการพักยอด'))).then(async () => {
      await Promise.all([refreshPOSCatalog(), refreshPOSStock(), refreshPOSSales()]);
      showToast('ลบรายการพักยอดและคืนสต็อกแล้ว', 'info');
    }).catch((requestError) => showToast(requestError instanceof Error ? requestError.message : 'ลบรายการพักยอดไม่สำเร็จ', 'error'));
  };

  const processBatchHeldPayment = async ({
    heldIds,
    paymentMethod,
    cashReceived,
    referenceNumber,
    customerNote,
    discountType: settlementDiscountType = 'amount',
    discountValue = 0,
  }: {
    heldIds: string[];
    paymentMethod: 'cash' | 'promptpay';
    cashReceived?: number;
    referenceNumber?: string;
    customerNote?: string;
    discountType?: 'amount' | 'percent';
    discountValue?: number;
  }): Promise<Order | null> => {
    const targets = heldOrders.filter((h) => heldIds.includes(h.id));
    if (targets.length === 0) {
      showToast('ไม่พบรายการพักยอดที่เลือก', 'error');
      return null;
    }

    const accountIDs: string[] = Array.from(new Set<string>(targets.flatMap((item) => item.billingAccountId ? [item.billingAccountId] : [])));
    if (accountIDs.length === 0 || targets.some((item) => !item.billingAccountId)) {
      showToast('ไม่พบบัญชีสมาชิกของรายการพักยอดที่เลือก', 'warning');
      return null;
    }
    try {
      const summaries = await Promise.all(accountIDs.map((accountID) => getPOSBillingSummary(accountID)));
      const grossTotalSatang = summaries.reduce((sum, summary) => sum + summary.totalSatang, 0);
      const posTotalSatang = summaries.reduce((sum, summary) => sum + summary.posTotalSatang, 0);
      const discountSatang = settlementDiscountType === 'percent'
        ? Math.round(posTotalSatang * Math.min(100, Math.max(0, discountValue)) / 100)
        : Math.min(posTotalSatang, Math.round(Math.max(0, discountValue) * 100));
      const totalSatang = grossTotalSatang - discountSatang;
      const receivedSatang = Math.round((cashReceived || 0) * 100);
      if (paymentMethod === 'cash' && receivedSatang < totalSatang) {
        showToast('ยอดเงินสดไม่เพียงพอสำหรับยอดรวม Match และ POS', 'warning');
        return null;
      }
      let allocatedCashSatang = 0;
	  let allocatedDiscountSatang = 0;
	  const settledSummaries: POSBillingSummary[] = [];
      for (let index = 0; index < summaries.length; index += 1) {
        const summary = summaries[index];
        const isLast = index === summaries.length - 1;
        const accountDiscountSatang = isLast
          ? discountSatang - allocatedDiscountSatang
          : Math.floor(discountSatang * summary.posTotalSatang / Math.max(1, posTotalSatang));
        const accountTotalSatang = summary.totalSatang - accountDiscountSatang;
        const accountCashSatang = paymentMethod === 'cash'
          ? (isLast ? receivedSatang - allocatedCashSatang : accountTotalSatang)
          : 0;
		const settlement = await settlePOSAccount({
          billingAccountId: summary.billingAccountId,
          method: paymentMethod === 'promptpay' ? 'promptpay' : 'cash',
          expectedTotalSatang: accountTotalSatang,
          cashReceivedSatang: accountCashSatang,
          referenceNumber,
          discountType: 'amount',
          discountAmountSatang: accountDiscountSatang,
        });
		settledSummaries.push(settlement.summary);
        allocatedCashSatang += accountCashSatang;
        allocatedDiscountSatang += accountDiscountSatang;
      }
      await refreshPOSSales();
      const customerNames = summaries.map((summary) => summary.displayName).join(', ');
      showToast(`รับชำระยอดรวม ${summaries.length} สมาชิกเรียบร้อยแล้ว`, 'success');
	  const itemsForSummary = (summary: POSBillingSummary): OrderItem[] => (summary.lines || []).flatMap((line) => {
		const entries = Array.isArray(line.snapshot?.items) ? line.snapshot.items : [];
		if (entries.length === 0) return [{ productId: line.sourceId, name: line.label, sku: '', price: line.amountSatang / 100, cost: 0, quantity: 1, total: line.amountSatang / 100 }];
		const sourceAmounts = entries.map((entry: any) => Number(entry.amountSatang ?? entry.lineTotalSatang ?? 0));
		const sourceTotal = sourceAmounts.reduce((sum, amount) => sum + amount, 0);
		const allocated = sourceAmounts.map((amount) => sourceTotal > 0 ? Math.floor(amount * line.amountSatang / sourceTotal) : 0);
		if (allocated.length > 0) allocated[0] += line.amountSatang - allocated.reduce((sum, amount) => sum + amount, 0);
		const chargeItems = entries.map((entry: any, index: number) => {
		  const quantity = Number(entry.quantity || 1);
		  return { productId: String(entry.productId || `${line.sourceId}-${index}`), name: String(entry.name || entry.productName || entry.label || line.label), sku: String(entry.sku || ''), price: allocated[index] / 100 / quantity, cost: Number(entry.unitCostSatang || 0) / 100, quantity, total: allocated[index] / 100, note: entry.note };
		});
		return chargeItems;
	  });
	  let receiptCashAllocated = 0;
	  const receipts = settledSummaries.map((summary, index): Order => {
		const accountTotal = summary.totalSatang / 100;
		const accountSubtotal = summaries[index].totalSatang / 100;
		const accountDiscount = Math.max(0, accountSubtotal - accountTotal);
		const isLast = index === settledSummaries.length - 1;
		const accountCash = paymentMethod === 'cash' ? (isLast ? (cashReceived || accountTotal) - receiptCashAllocated : accountTotal) : undefined;
		receiptCashAllocated += accountCash || 0;
		return { id: summary.paymentId || `payment-${Date.now()}-${index}`, orderNumber: summary.paymentId || `PAY-${Date.now()}-${index + 1}`, items: itemsForSummary(summary), subtotal: accountSubtotal, discount: accountDiscount, discountType: 'amount', vatAmount: 0, vatRate: 0, isVatIncluded: true, total: accountTotal, paymentMethod: paymentMethod === 'promptpay' ? 'promptpay' : 'cash', cashReceived: accountCash, change: Math.max(0, (accountCash || 0) - accountTotal), status: 'completed', createdAt: new Date().toISOString(), cashierName: currentPOSActorNameRef.current, customerNote: customerNote || summary.displayName, referenceNumber, matchTotal: summary.matchTotalSatang / 100, posTotal: summary.posTotalSatang / 100, billingLines: summary.lines };
	  });
	  setReceiptBatch(receipts);
	  setSelectedOrderForReceipt(receipts[0] || null);
	  return receipts[0] || null;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'รับชำระยอดรวมไม่สำเร็จ', 'error');
      return null;
    }

    /* Legacy local aggregation retained below as a UI calculation reference. */

    // Consolidate all items
    const rawItems: OrderItem[] = [];
    let subtotal = 0;
    let totalDiscountAmount = 0;

    targets.forEach((h) => {
      // Calculate discount for each held order
      let dAmt = 0;
      if (h.discountType === 'percent') {
        dAmt = (h.subtotal * h.discount) / 100;
      } else {
        dAmt = h.discount || 0;
      }
      totalDiscountAmount += Math.min(dAmt, h.subtotal);

      h.items.forEach((item) => {
        const itemLineTotal = item.product.price * item.quantity;
        subtotal += itemLineTotal;
        rawItems.push({
          productId: item.product.id,
          name: item.product.name,
          sku: item.product.sku,
          price: item.product.price,
          cost: item.product.cost,
          quantity: item.quantity,
          total: itemLineTotal,
          note: item.note ? `${item.note} [${h.heldNumber}]` : `[${h.heldNumber}]`,
        });
      });
    });

    // Compute Tax & Final Total
    const netBeforeVat = Math.max(0, subtotal - totalDiscountAmount);
    let vatAmount = 0;
    let total = netBeforeVat;

    if (settings.vatEnabled && settings.vatType === 'included') {
      vatAmount = (netBeforeVat * settings.vatRate) / (100 + settings.vatRate);
      total = netBeforeVat;
    } else if (settings.vatEnabled) {
      vatAmount = (netBeforeVat * settings.vatRate) / 100;
      total = netBeforeVat + vatAmount;
    }

    const orderSeq = String(orders.length + 1).padStart(4, '0');
    const datePrefix = new Date().toISOString().slice(0, 10).replace(/-/g, '');
    const orderNumber = `INV-${datePrefix}-${orderSeq}`;

    const change = cashReceived ? Math.max(0, cashReceived - total) : 0;

    const heldRefTags = targets.map((h) => `${h.heldNumber}${h.customerName ? ` (${h.customerName})` : ''}`).join(', ');
    const finalNote = [
      `ชำระรวม ${targets.length} รายการพักยอด: ${heldRefTags}`,
      customerNote,
    ]
      .filter(Boolean)
      .join(' • ');

    const newOrder: Order = {
      id: 'ord-' + Date.now(),
      orderNumber,
      items: rawItems,
      subtotal,
      discount: totalDiscountAmount,
      discountType: 'amount',
      vatRate: settings.vatEnabled ? settings.vatRate : 0,
      vatAmount,
      isVatIncluded: settings.vatEnabled && settings.vatType === 'included',
      total,
      paymentMethod,
      cashReceived,
      change,
      status: 'completed',
      createdAt: new Date().toISOString(),
      cashierName: currentPOSActorNameRef.current,
      customerNote: finalNote,
      referenceNumber: referenceNumber || (paymentMethod === 'promptpay' ? `PP-${Date.now().toString().slice(-8)}` : undefined),
    };

    // Deduct stock for all items
    setProducts((prevProducts) =>
      prevProducts.map((prod) => {
        const itemQuantitySum = rawItems
          .filter((it) => it.productId === prod.id)
          .reduce((sum, it) => sum + it.quantity, 0);
        if (itemQuantitySum > 0) {
          return withSaleStockDelta(prod, -itemQuantitySum);
        }
        return prod;
      })
    );

    // Remove from held orders
    setHeldOrders((prev) => prev.filter((h) => !heldIds.includes(h.id)));

    // Save order
    setOrders((prev) => [newOrder, ...prev]);

    // Celebration & Audio
    playBeep('success');
    confetti({
      particleCount: 90,
      spread: 75,
      origin: { y: 0.6 },
    });

    // Broadcast order completed to Customer Display
    broadcastCustomerDisplay({
      type: 'ORDER_COMPLETED',
      payload: {
        order: newOrder,
      },
    });

    showToast(`ชำระเงินรวมสำเร็จ ${targets.length} บิล (${orderNumber})`, 'success');

    // Auto open receipt
    setSelectedOrderForReceipt(newOrder);

    return newOrder;
  };

  // Payment Processing & Checkout
  const processPayment = async ({
    paymentMethod,
    cashReceived,
    referenceNumber,
  }: {
    paymentMethod: 'cash' | 'promptpay';
    cashReceived?: number;
    referenceNumber?: string;
    customerNote?: string;
  }): Promise<Order | null> => {
    if (checkoutInFlightRef.current || holdInFlightRef.current || cart.length === 0) return null;
    if (editingHeldOrder?.split) { showToast('กรุณาพักบิลหารหลังแก้ไข แล้วชำระแต่ละส่วนจากหน้าบิล', 'warning'); return null; }
    const input = {
      action: 'pay' as const, buyerType: 'anonymous' as const, method: paymentMethod,
      discountType, discountAmountSatang: discountType === 'amount' ? Math.round(discount * 100) : 0,
      discountRateBps: discountType === 'percent' ? Math.round(discount * 100) : 0,
      expectedTotalSatang: Math.round(cartTotals.total * 100),
      cashReceivedSatang: Math.round((cashReceived || 0) * 100), referenceNumber,
      replaceSaleIds: editingHeldOrder?.saleIds || [],
      items: cart.map(item => ({ productId: item.product.id, quantity: item.quantity, note: item.note })),
    };
    const fingerprint = JSON.stringify(input);
    const previous = checkoutAttemptRef.current;
    if (previous && previous.fingerprint !== fingerprint) {
      showToast('ยังไม่ได้รับผลยืนยันรายการก่อนหน้า กรุณาตรวจสอบและยืนยันด้วยยอดและวิธีชำระเดิม', 'error');
      return null;
    }
    const attempt = previous || { requestId: crypto.randomUUID(), fingerprint };
    checkoutAttemptRef.current = attempt;
    checkoutInFlightRef.current = true;
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 20000);
    try {
      const result = await createPOSSale({ ...input, requestId: attempt.requestId }, controller.signal);
      if (!result.saleId || !result.status) {
        throw new Error('ยังไม่ได้รับผลการชำระเงิน กรุณากดยืนยันรายการเดิมอีกครั้ง');
      }
      if (result.status !== 'paid') {
        checkoutAttemptRef.current = null;
        showToast('บิลนี้ไม่ได้อยู่ในสถานะชำระแล้ว กรุณาตรวจสอบรายการ', 'error');
        return null;
      }
      // Older servers return only the sale ID. Keep the same idempotency key
      // if reading that receipt fails, so retrying cannot create a second bill.
      const completedSale = result.sale || (await listPOSSales('all', controller.signal)).find(sale => sale.id === result.saleId);
      if (!completedSale || completedSale.status !== 'paid' || completedSale.id !== result.saleId) {
        throw new Error('บันทึกการขายแล้ว แต่ยังอ่านใบเสร็จไม่ได้ กรุณายืนยันรายการเดิมอีกครั้ง');
      }
      const completedOrder = saleToOrder(completedSale);
      setOrders(current => [completedOrder, ...current.filter(order => order.id !== completedOrder.id)]);
      if (editingHeldOrder) void refreshAffectedReceivables(result.affectedAccountIds || [editingHeldOrder.billingAccountId || '']).catch(() => undefined);
      if (result.stockBalances) {
        applyStockBalances(result.stockBalances);
      } else {
        void refreshPOSCatalog();
      }
      checkoutAttemptRef.current = null;
      resetCart();
      setSelectedOrderForReceipt(completedOrder);
      broadcastCustomerDisplay({ type: 'ORDER_COMPLETED', payload: { order: completedOrder } });
      showToast(`ชำระเงินสำเร็จ บิลเลขที่ ${result.saleId}`, 'success');
      try {
        playBeep('success');
        confetti({ particleCount: 80, spread: 70, origin: { y: 0.6 } });
      } catch {
        // Receipt and stock updates are already complete.
      }
      return completedOrder;
    } catch (requestError) {
      if (requestError instanceof POSApiError && requestError.status >= 400 && requestError.status < 500 && requestError.status !== 408 && !previous) {
        checkoutAttemptRef.current = null;
      }
      showToast(controller.signal.aborted
        ? 'ยังไม่ได้รับผลการชำระเงิน กรุณากดยืนยันรายการเดิมอีกครั้ง ระบบจะตรวจสอบบิลเดิม'
        : requestError instanceof Error ? requestError.message : 'ชำระเงินไม่สำเร็จ', 'error');
      return null;
    } finally {
      window.clearTimeout(timeout);
      checkoutInFlightRef.current = false;
    }
  };

  const refundOrder = (orderId: string, reason?: string) => {
    const targetOrder = orders.find((o) => o.id === orderId);
    if (!targetOrder || targetOrder.status === 'refunded') return;

    // Restore stock
    setProducts((prevProducts) =>
      prevProducts.map((prod) => {
        const itemMatch = targetOrder.items.find((item) => item.productId === prod.id);
        if (itemMatch) {
          return withSaleStockDelta(prod, itemMatch.quantity);
        }
        return prod;
      })
    );

    // Update order status
    setOrders((prev) =>
      prev.map((o) =>
        o.id === orderId
          ? {
              ...o,
              status: 'refunded',
              customerNote: reason ? `[คืนเงิน] ${reason}` : o.customerNote,
            }
          : o
      )
    );

    playBeep('alert');
    showToast(`คืนเงินบิล ${targetOrder.orderNumber} และคืนสต็อกสำเร็จ`, 'info');
  };

  const cancelOrder = (orderId: string) => {
    setOrders((prev) =>
      prev.map((o) => (o.id === orderId ? { ...o, status: 'cancelled' } : o))
    );
    showToast('ยกเลิกบิลเรียบร้อยแล้ว', 'info');
  };

  // Stock In / Out / Adjust
  const stockIn = (productId: string, quantity: number, supplierName: string, reason: string, cost?: number) => {
    const supplierId = suppliers.find((supplier) => supplier.name === supplierName)?.id;
    void batchStockOperation({ type: 'in', items: [{ productId, quantity, cost, totalValue: quantity * (cost || 0) }], supplierId, supplierName, reason });
  };

  const stockOut = (productId: string, quantity: number, reason: string) => {
    void batchStockOperation({ type: 'out', items: [{ productId, quantity }], reason });
  };

  const adjustStock = (productId: string, newStock: number, reason: string) => {
    void batchStockOperation({ type: 'adjust', items: [{ productId, quantity: newStock }], reason });
  };

  // Batch Multi-Product Stock Operation (รับเข้า / เบิกออก / ปรับปรุงสต็อก แบบหลายรายการ)
  const batchStockOperation = ({
    type,
    items,
    supplierName,
    supplierId,
    reason,
    referenceNo,
    externalReferenceNo,
    discountType = 'amount',
    discountAmountSatang = 0,
    discountRateBps = 0,
    stockLocation,
    sourceStockLocation,
    destinationStockLocation,
  }: {
    type: 'in' | 'out' | 'adjust' | 'transfer';
    stockLocation?: 'primary' | 'secondary';
    sourceStockLocation?: 'primary' | 'secondary';
    destinationStockLocation?: 'primary' | 'secondary';
    items: Array<{
      productId: string;
      quantity: number;
      cost?: number;
      totalValue?: number;
      note?: string;
    }>;
    supplierName?: string;
    supplierId?: string;
    reason: string;
    referenceNo?: string;
    externalReferenceNo?: string;
    discountType?: 'none' | 'amount' | 'percent';
    discountAmountSatang?: number;
    discountRateBps?: number;
  }): Promise<boolean> => {
    if (!items || items.length === 0) {
      showToast('กรุณาเลือกรายการสินค้าอย่างน้อย 1 รายการ', 'warning');
      return Promise.resolve(false);
    }
    const docRef = referenceNo || `${type === 'in' ? 'RCV' : type === 'out' ? 'OUT' : 'ADJ'}-${Date.now().toString().slice(-8)}`;
    const input: POSStockBatchInput = {
      name: docRef,
      mode: type,
      stockLocation: stockLocation || settings.saleStockLocation,
      sourceStockLocation,
      destinationStockLocation,
      note: reason,
      supplierId: type === 'in' ? (supplierId || suppliers.find((supplier) => supplier.name === supplierName)?.id) : undefined,
      externalReferenceNo: type === 'in' ? externalReferenceNo : undefined,
      discountType: discountType === 'none' ? 'amount' : discountType,
      discountAmountSatang: type === 'in' ? discountAmountSatang : 0,
      discountRateBps: type === 'in' ? discountRateBps : 0,
      items: items.map((item) => ({
        productId: item.productId,
        quantity: type === 'adjust' ? 0 : item.quantity,
        targetQuantity: type === 'adjust' ? item.quantity : undefined,
        totalValueSatang: type === 'in' ? Math.round((item.totalValue ?? (item.cost || 0) * item.quantity) * 100) : undefined,
        note: item.note,
      })),
    };
    return createPOSStockBatch(input)
      .then(async () => {
        await Promise.all([refreshPOSCatalog(), refreshPOSStock()]);
        const typeLabel = type === 'in' ? 'รับเข้า' : type === 'out' ? 'เบิกจ่ายออก' : type === 'transfer' ? 'โอนย้าย' : 'ปรับยอด';
        playBeep('success');
        showToast(`บันทึกเอกสาร ${docRef} (${typeLabel} ${items.length} รายการ) สำเร็จ`, 'success');
        return true;
      })
      .catch((requestError) => {
        showToast(requestError instanceof Error ? requestError.message : 'บันทึกเอกสารสต็อกไม่สำเร็จ', 'error');
        return false;
      });
  };

  const cancelStockBatch = async (batchId: string, reason: string): Promise<boolean> => {
    try {
      await cancelPOSStockBatch(batchId, reason);
      await Promise.all([refreshPOSCatalog(), refreshPOSStock()]);
      playBeep('success');
      showToast('ยกเลิกเอกสารสต็อกและคืนยอดเรียบร้อยแล้ว', 'success');
      return true;
    } catch (requestError) {
      let message = requestError instanceof Error ? requestError.message : 'ยกเลิกเอกสารสต็อกไม่สำเร็จ';
      if (requestError instanceof POSApiError && requestError.code === 'STOCK_BATCH_CANCEL_INSUFFICIENT_STOCK') {
        const productName = typeof requestError.details?.productName === 'string' ? requestError.details.productName : '';
        const available = typeof requestError.details?.available === 'number' ? requestError.details.available : undefined;
        const required = typeof requestError.details?.required === 'number' ? requestError.details.required : undefined;
        message = `${message}${productName ? `: ${productName}` : ''}${available !== undefined && required !== undefined ? ` (คงเหลือ ${available}, ต้องใช้ ${required})` : ''}`;
      }
      showToast(message, 'error');
      return false;
    }
  };

  // Suppliers CRUD
  const addSupplier = async (supplierData: Omit<Supplier, 'id' | 'productsCount'>): Promise<boolean> => {
    try {
      const created = await createPOSSupplier({
        name: supplierData.name,
        contactPerson: supplierData.contactPerson,
        phone: supplierData.phone,
        email: supplierData.email,
        address: supplierData.address,
      });
      setSuppliers((prev) => [supplierFromAPI(created), ...prev]);
      showToast(`เพิ่มซัพพลายเออร์ "${created.name}" สำเร็จ`, 'success');
      return true;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'เพิ่มซัพพลายเออร์ไม่สำเร็จ', 'error');
      return false;
    }
  };

  const updateSupplier = async (id: string, updated: Partial<Supplier>): Promise<boolean> => {
    const current = suppliers.find((supplier) => supplier.id === id);
    if (!current) return false;
    try {
      const saved = await updatePOSSupplier(id, { ...current, ...updated });
      setSuppliers((prev) => prev.map((supplier) => supplier.id === id ? supplierFromAPI(saved) : supplier));
      showToast('อัปเดตข้อมูลซัพพลายเออร์สำเร็จ', 'success');
      return true;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'อัปเดตซัพพลายเออร์ไม่สำเร็จ', 'error');
      return false;
    }
  };

  const deleteSupplier = async (id: string): Promise<boolean> => {
    try {
      await deletePOSSupplier(id);
      setSuppliers((prev) => prev.filter((supplier) => supplier.id !== id));
      showToast('ลบซัพพลายเออร์แล้ว', 'info');
      return true;
    } catch (requestError) {
      showToast(requestError instanceof Error ? requestError.message : 'ลบซัพพลายเออร์ไม่สำเร็จ', 'error');
      return false;
    }
  };

  return (
    <PosContext.Provider
      value={{
        permissions,
        activeTab,
        setActiveTab,
        theme,
        setTheme,
        toggleTheme,
        settings,
        updateSettings,
        setHardwareKeyboardMode,
        members,
        categories,
        addCategory,
        updateCategory,
        deleteCategory,
        units,
        addUnit,
        updateUnit,
        deleteUnit,
        noteOptions,
        addNoteOption,
        updateNoteOption,
        deleteNoteOption,
        broadcastCustomerDisplay,
        openCustomerDisplayWindow,
        customerDisplayStatus,
        products,
        addProduct,
        updateProduct,
        deleteProduct,
        cart,
        addToCart,
        updateCartQuantity,
        updateCartItemNote,
        removeFromCart,
        clearCart,
        discount,
        discountType,
        setDiscount,
        cartTotals,
        heldOrders,
        heldPagination,
        editingHeldOrder,
        refreshHeldOrders,
        loadHeldDetails: refreshAffectedReceivables,
        holdCurrentCart,
        resumeHeldOrder,
        deleteHeldOrder,
        processBatchHeldPayment,
        orders,
        processPayment,
        refundOrder,
        cancelOrder,
        stockMovements,
        stockBatches,
        stockSummary,
        stockIn,
        stockOut,
        adjustStock,
        batchStockOperation,
        cancelStockBatch,
        suppliers,
        addSupplier,
        updateSupplier,
        deleteSupplier,
        selectedOrderForReceipt,
        setSelectedOrderForReceipt,
        receiptBatch,
        setReceiptBatch,
        playBeep,
        toast,
        showToast,
      }}
    >
      {children}
    </PosContext.Provider>
  );
};

export const usePos = () => {
  const context = useContext(PosContext);
  if (!context) {
    throw new Error('usePos must be used within a PosProvider');
  }
  return context;
};
