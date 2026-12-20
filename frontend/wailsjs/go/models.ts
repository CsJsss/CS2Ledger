export namespace analytics {

	export class Config {
	    nameRegexList: string[];
	    platformFees: Record<string, number>;

	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nameRegexList = source["nameRegexList"];
	        this.platformFees = source["platformFees"];
	    }
	}

}

export namespace bill {
	
	export class PaginatedBills {
	    records: model.BillRecord[];
	    totalCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PaginatedBills(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.records = this.convertValues(source["records"], model.BillRecord);
	        this.totalCount = source["totalCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace inventory {
	
	export class DailyBuyItem {
	    itemName: string;
	    exterior: string;
	    quantity: number;
	    buyPrice: number;
	    totalCost: number;
	    marketPrice?: number;
	    unrealizedPl?: number;
	    platform: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new DailyBuyItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.exterior = source["exterior"];
	        this.quantity = source["quantity"];
	        this.buyPrice = source["buyPrice"];
	        this.totalCost = source["totalCost"];
	        this.marketPrice = source["marketPrice"];
	        this.unrealizedPl = source["unrealizedPl"];
	        this.platform = source["platform"];
	        this.status = source["status"];
	    }
	}
	export class DailyBuyGroup {
	    date: string;
	    dayOfWeek: string;
	    items: DailyBuyItem[];
	    totalCount: number;
	    totalCost: number;
	    totalMarketValue?: number;
	
	    static createFrom(source: any = {}) {
	        return new DailyBuyGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.dayOfWeek = source["dayOfWeek"];
	        this.items = this.convertValues(source["items"], DailyBuyItem);
	        this.totalCount = source["totalCount"];
	        this.totalCost = source["totalCost"];
	        this.totalMarketValue = source["totalMarketValue"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class DailyBuyMonthGroup {
	    month: string;
	    dayGroups: DailyBuyGroup[];
	    totalCount: number;
	    totalCost: number;
	    totalMarketValue?: number;
	
	    static createFrom(source: any = {}) {
	        return new DailyBuyMonthGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.month = source["month"];
	        this.dayGroups = this.convertValues(source["dayGroups"], DailyBuyGroup);
	        this.totalCount = source["totalCount"];
	        this.totalCost = source["totalCost"];
	        this.totalMarketValue = source["totalMarketValue"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DailyBuyPaginated {
	    months: DailyBuyMonthGroup[];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new DailyBuyPaginated(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.months = this.convertValues(source["months"], DailyBuyMonthGroup);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InventoryGroup {
	    itemName: string;
	    exterior: string;
	    csqaqGoodsId?: number;
	    marketHashName: string;
	    weaponType: string;
	    count: number;
	    totalQuantity: number;
	    totalBuyPrice: number;
	    avgBuyPrice: number;
	    marketPrice?: number;
	    marketPriceUpdatedAt?: number;
	    unrealizedPl?: number;
	    instances: model.InventoryItem[];
	
	    static createFrom(source: any = {}) {
	        return new InventoryGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.exterior = source["exterior"];
	        this.csqaqGoodsId = source["csqaqGoodsId"];
	        this.marketHashName = source["marketHashName"];
	        this.weaponType = source["weaponType"];
	        this.count = source["count"];
	        this.totalQuantity = source["totalQuantity"];
	        this.totalBuyPrice = source["totalBuyPrice"];
	        this.avgBuyPrice = source["avgBuyPrice"];
	        this.marketPrice = source["marketPrice"];
	        this.marketPriceUpdatedAt = source["marketPriceUpdatedAt"];
	        this.unrealizedPl = source["unrealizedPl"];
	        this.instances = this.convertValues(source["instances"], model.InventoryItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RentalSummary {
	    totalDays: number;
	    totalIncome: number;
	    rentCount: number;
	
	    static createFrom(source: any = {}) {
	        return new RentalSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalDays = source["totalDays"];
	        this.totalIncome = source["totalIncome"];
	        this.rentCount = source["rentCount"];
	    }
	}
	export class ItemDetail {
	    item: model.InventoryItem;
	    rentalHistory: model.RentalRecord[];
	    rentalSummary: RentalSummary;
	
	    static createFrom(source: any = {}) {
	        return new ItemDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.item = this.convertValues(source["item"], model.InventoryItem);
	        this.rentalHistory = this.convertValues(source["rentalHistory"], model.RentalRecord);
	        this.rentalSummary = this.convertValues(source["rentalSummary"], RentalSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PaginatedGroups {
	    groups: InventoryGroup[];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new PaginatedGroups(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.groups = this.convertValues(source["groups"], InventoryGroup);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace leaseauto {

	export class IncomeDay {
	    Day: string;
	    RentFen: number;
	    RenewalFen: number;
	    FeeFen: number;
	    NetFen: number;

	    static createFrom(source: any = {}) {
	        return new IncomeDay(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Day = source["Day"];
	        this.RentFen = source["RentFen"];
	        this.RenewalFen = source["RenewalFen"];
	        this.FeeFen = source["FeeFen"];
	        this.NetFen = source["NetFen"];
	    }
	}
	export class LeaseActiveOrder {
	    OrderID: string;
	    AssetID: string;
	    TemplateID: string;
	    ItemName: string;
	    Category: string;
	    OrderStatus: string;
	    SubletEnabled?: boolean;
	    LeaseDays: number;
	    DailyRentFen?: number;
	    ReferenceFen: number;
	    ExpiresAt: number;

	    static createFrom(source: any = {}) {
	        return new LeaseActiveOrder(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.OrderID = source["OrderID"];
	        this.AssetID = source["AssetID"];
	        this.TemplateID = source["TemplateID"];
	        this.ItemName = source["ItemName"];
	        this.Category = source["Category"];
	        this.OrderStatus = source["OrderStatus"];
	        this.SubletEnabled = source["SubletEnabled"];
	        this.LeaseDays = source["LeaseDays"];
	        this.DailyRentFen = source["DailyRentFen"];
	        this.ReferenceFen = source["ReferenceFen"];
	        this.ExpiresAt = source["ExpiresAt"];
	    }
	}
	export class LeaseActiveAnalysis {
	    AccountID: number;
	    CollectedAt: number;
	    Orders: LeaseActiveOrder[];
	    PendingExcluded: number;
	    PlatformSummary?: platform.LeaseOrderSummary;

	    static createFrom(source: any = {}) {
	        return new LeaseActiveAnalysis(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.AccountID = source["AccountID"];
	        this.CollectedAt = source["CollectedAt"];
	        this.Orders = this.convertValues(source["Orders"], LeaseActiveOrder);
	        this.PendingExcluded = source["PendingExcluded"];
	        this.PlatformSummary = this.convertValues(source["PlatformSummary"], platform.LeaseOrderSummary);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

	export class LeaseIncome {
	    RentFen: number;
	    RenewalFen: number;
	    FeeFen: number;
	    NetFen: number;
	    LastBillSyncAt: number;
	    Days: IncomeDay[];
	    Bills: model.BillRecord[];

	    static createFrom(source: any = {}) {
	        return new LeaseIncome(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.RentFen = source["RentFen"];
	        this.RenewalFen = source["RenewalFen"];
	        this.FeeFen = source["FeeFen"];
	        this.NetFen = source["NetFen"];
	        this.LastBillSyncAt = source["LastBillSyncAt"];
	        this.Days = this.convertValues(source["Days"], IncomeDay);
	        this.Bills = this.convertValues(source["Bills"], model.BillRecord);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PlanEntry {
	    EnableZeroCD: boolean;
	    DeliveryState: string;
	    ReferenceFen: number;
	    RentFloorFen: number;
	    Kind: string;
	    ExternalID: string;
	    ItemName: string;
	    AssetID: string;
	    TemplateID: string;
	    Eligible?: boolean;
	    Expiring: boolean;
	    ExpiresAt: number;
	    DepositFen?: number;
	    MaxDays?: number;
	    CanSell: boolean;
	    CompensationType?: number;
	    Category: string;
	    PricingMode: string;
	    DepositRange?: platform.DepositRange;
	    MarketLowShortFen?: number;
	    MarketLowLongFen?: number;
	    QuotedAt: number;
	    PricingReason: string;
	    Channel: string;
	    Action: string;
	    Reason: string;
	    OutOfScope: boolean;
	    CurrentShortFen?: number;
	    CurrentLongFen?: number;
	    SuggestedShortFen?: number;
	    SuggestedLongFen?: number;
	    NextCheckAt: number;
	    PausedReason: string;

	    static createFrom(source: any = {}) {
	        return new PlanEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.EnableZeroCD = source["EnableZeroCD"];
	        this.DeliveryState = source["DeliveryState"];
	        this.ReferenceFen = source["ReferenceFen"];
	        this.RentFloorFen = source["RentFloorFen"];
	        this.Kind = source["Kind"];
	        this.ExternalID = source["ExternalID"];
	        this.ItemName = source["ItemName"];
	        this.AssetID = source["AssetID"];
	        this.TemplateID = source["TemplateID"];
	        this.Eligible = source["Eligible"];
	        this.Expiring = source["Expiring"];
	        this.ExpiresAt = source["ExpiresAt"];
	        this.DepositFen = source["DepositFen"];
	        this.MaxDays = source["MaxDays"];
	        this.CanSell = source["CanSell"];
	        this.CompensationType = source["CompensationType"];
	        this.Category = source["Category"];
	        this.PricingMode = source["PricingMode"];
	        this.DepositRange = this.convertValues(source["DepositRange"], platform.DepositRange);
	        this.MarketLowShortFen = source["MarketLowShortFen"];
	        this.MarketLowLongFen = source["MarketLowLongFen"];
	        this.QuotedAt = source["QuotedAt"];
	        this.PricingReason = source["PricingReason"];
	        this.Channel = source["Channel"];
	        this.Action = source["Action"];
	        this.Reason = source["Reason"];
	        this.OutOfScope = source["OutOfScope"];
	        this.CurrentShortFen = source["CurrentShortFen"];
	        this.CurrentLongFen = source["CurrentLongFen"];
	        this.SuggestedShortFen = source["SuggestedShortFen"];
	        this.SuggestedLongFen = source["SuggestedLongFen"];
	        this.NextCheckAt = source["NextCheckAt"];
	        this.PausedReason = source["PausedReason"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LeasePreview {
	    AccountID: number;
	    CollectedAt: number;
	    Warnings: string[];
	    Policies: model.LeasePolicy[];
	    Targets: model.LeaseTarget[];
	    Entries: PlanEntry[];
	    Actions: model.LeaseAction[];

	    static createFrom(source: any = {}) {
	        return new LeasePreview(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.AccountID = source["AccountID"];
	        this.CollectedAt = source["CollectedAt"];
	        this.Warnings = source["Warnings"];
	        this.Policies = this.convertValues(source["Policies"], model.LeasePolicy);
	        this.Targets = this.convertValues(source["Targets"], model.LeaseTarget);
	        this.Entries = this.convertValues(source["Entries"], PlanEntry);
	        this.Actions = this.convertValues(source["Actions"], model.LeaseAction);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class DailyBillPoint {
	    date: string;
	    typeId: number;
	    thisMoney: number;
	
	    static createFrom(source: any = {}) {
	        return new DailyBillPoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.typeId = source["typeId"];
	        this.thisMoney = source["thisMoney"];
	    }
	}
	export class DashboardSummary {
	    realizedPl: number;
	    inventoryCount: number;
	    inventoryCost: number;
	    inventoryMarketValue: number;
	    priceSource: string;
	    completedTrades: number;
	    totalRentalIncome: number;
	    totalAvailableBalance: number;
	    totalFrozenBalance: number;
	    totalInstantBalance: number;
	    totalPurchaseBalance: number;
	
	    static createFrom(source: any = {}) {
	        return new DashboardSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.realizedPl = source["realizedPl"];
	        this.inventoryCount = source["inventoryCount"];
	        this.inventoryCost = source["inventoryCost"];
	        this.inventoryMarketValue = source["inventoryMarketValue"];
	        this.priceSource = source["priceSource"];
	        this.completedTrades = source["completedTrades"];
	        this.totalRentalIncome = source["totalRentalIncome"];
	        this.totalAvailableBalance = source["totalAvailableBalance"];
	        this.totalFrozenBalance = source["totalFrozenBalance"];
	        this.totalInstantBalance = source["totalInstantBalance"];
	        this.totalPurchaseBalance = source["totalPurchaseBalance"];
	    }
	}
	export class UserSettings {
	    autoSyncIntervalMin: number;
	    priceSource: string;
	    priceCacheTtl: number;
	
	    static createFrom(source: any = {}) {
	        return new UserSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoSyncIntervalMin = source["autoSyncIntervalMin"];
	        this.priceSource = source["priceSource"];
	        this.priceCacheTtl = source["priceCacheTtl"];
	    }
	}

}

export namespace model {
	
	export class Account {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    name: string;
	    platform: string;
	    availableBalance: number;
	    frozenBalance: number;
	    instantBalance: number;
	    purchaseBalance: number;
	    remark: string;
	    status: string;
	    autoSync: boolean;
	    lastSyncAt?: number;
	    billLastSyncAt?: number;
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.name = source["name"];
	        this.platform = source["platform"];
	        this.availableBalance = source["availableBalance"];
	        this.frozenBalance = source["frozenBalance"];
	        this.instantBalance = source["instantBalance"];
	        this.purchaseBalance = source["purchaseBalance"];
	        this.remark = source["remark"];
	        this.status = source["status"];
	        this.autoSync = source["autoSync"];
	        this.lastSyncAt = source["lastSyncAt"];
	        this.billLastSyncAt = source["billLastSyncAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BillRecord {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    accountId: number;
	    platform: string;
	    typeId: number;
	    typeName: string;
	    thisMoney: number;
	    orderNo: string;
	    addTime: number;
	
	    static createFrom(source: any = {}) {
	        return new BillRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.accountId = source["accountId"];
	        this.platform = source["platform"];
	        this.typeId = source["typeId"];
	        this.typeName = source["typeName"];
	        this.thisMoney = source["thisMoney"];
	        this.orderNo = source["orderNo"];
	        this.addTime = source["addTime"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GoodsPrice {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    goodId: number;
	    parentGoodId?: number;
	    variantKey: string;
	    variantLabel: string;
	    name: string;
	    marketHashName: string;
	    groupHashName: string;
	    typeLocalizedName: string;
	    rarityLocalizedName: string;
	    exteriorLocalizedName: string;
	    img: string;
	    buffSellPrice: number;
	    buffBuyPrice: number;
	    buffSellNum: number;
	    buffBuyNum: number;
	    yyypSellPrice: number;
	    yyypBuyPrice: number;
	    yyypSellNum: number;
	    yyypBuyNum: number;
	    yyypLeasePrice: number;
	    yyypLongLeasePrice: number;
	    yyypLeaseNum: number;
	    yyypLeaseAnnual: number;
	    yyypLongLeaseAnnual: number;
	    yyypTransferPrice: number;
	    yyypSteamPrice: number;
	    c5SellPrice: number;
	    c5BuyPrice: number;
	    c5SellNum: number;
	    c5BuyNum: number;
	    c5LeasePrice: number;
	    c5LongLeasePrice: number;
	    igxeSellPrice: number;
	    igxeBuyPrice: number;
	    igxeSellNum: number;
	    igxeBuyNum: number;
	    igxeLeasePrice: number;
	    igxeLongLeasePrice: number;
	    igxeLeaseNum: number;
	    ecoSellPrice: number;
	    ecoBuyPrice: number;
	    ecoSellNum: number;
	    ecoBuyNum: number;
	    sellPriceRate1: number;
	    sellPriceRate7: number;
	    sellPriceRate15: number;
	    sellPriceRate30: number;
	    sellPriceRate90: number;
	    sellPriceRate180: number;
	    sellPriceRate365: number;
	    statistic: number;
	    rankNum: number;
	    rankNumChange: number;
	    turnoverNumber: number;
	    turnoverAvgPrice: number;
	    minFloat: number;
	    maxFloat: number;
	    buffId: number;
	    yyypId: number;
	    c5Id: number;
	    igxeId: number;
	    ecoId: number;
	    ecoSkuId: string;
	    defIndex: number;
	    paintIndex: number;
	    bestBuyPlatform: string;
	    bestBuyPrice: number;
	    bestSellPlatform: string;
	    bestSellPrice: number;
	    maxSpread: number;
	    maxSpreadRate: number;
	    isStarred: boolean;
	    rawJson: string;
	    csqaqUpdatedAt: number;

	    static createFrom(source: any = {}) {
	        return new GoodsPrice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.goodId = source["goodId"];
	        this.parentGoodId = source["parentGoodId"];
	        this.variantKey = source["variantKey"];
	        this.variantLabel = source["variantLabel"];
	        this.name = source["name"];
	        this.marketHashName = source["marketHashName"];
	        this.groupHashName = source["groupHashName"];
	        this.typeLocalizedName = source["typeLocalizedName"];
	        this.rarityLocalizedName = source["rarityLocalizedName"];
	        this.exteriorLocalizedName = source["exteriorLocalizedName"];
	        this.img = source["img"];
	        this.buffSellPrice = source["buffSellPrice"];
	        this.buffBuyPrice = source["buffBuyPrice"];
	        this.buffSellNum = source["buffSellNum"];
	        this.buffBuyNum = source["buffBuyNum"];
	        this.yyypSellPrice = source["yyypSellPrice"];
	        this.yyypBuyPrice = source["yyypBuyPrice"];
	        this.yyypSellNum = source["yyypSellNum"];
	        this.yyypBuyNum = source["yyypBuyNum"];
	        this.yyypLeasePrice = source["yyypLeasePrice"];
	        this.yyypLongLeasePrice = source["yyypLongLeasePrice"];
	        this.yyypLeaseNum = source["yyypLeaseNum"];
	        this.yyypLeaseAnnual = source["yyypLeaseAnnual"];
	        this.yyypLongLeaseAnnual = source["yyypLongLeaseAnnual"];
	        this.yyypTransferPrice = source["yyypTransferPrice"];
	        this.yyypSteamPrice = source["yyypSteamPrice"];
	        this.c5SellPrice = source["c5SellPrice"];
	        this.c5BuyPrice = source["c5BuyPrice"];
	        this.c5SellNum = source["c5SellNum"];
	        this.c5BuyNum = source["c5BuyNum"];
	        this.c5LeasePrice = source["c5LeasePrice"];
	        this.c5LongLeasePrice = source["c5LongLeasePrice"];
	        this.igxeSellPrice = source["igxeSellPrice"];
	        this.igxeBuyPrice = source["igxeBuyPrice"];
	        this.igxeSellNum = source["igxeSellNum"];
	        this.igxeBuyNum = source["igxeBuyNum"];
	        this.igxeLeasePrice = source["igxeLeasePrice"];
	        this.igxeLongLeasePrice = source["igxeLongLeasePrice"];
	        this.igxeLeaseNum = source["igxeLeaseNum"];
	        this.ecoSellPrice = source["ecoSellPrice"];
	        this.ecoBuyPrice = source["ecoBuyPrice"];
	        this.ecoSellNum = source["ecoSellNum"];
	        this.ecoBuyNum = source["ecoBuyNum"];
	        this.sellPriceRate1 = source["sellPriceRate1"];
	        this.sellPriceRate7 = source["sellPriceRate7"];
	        this.sellPriceRate15 = source["sellPriceRate15"];
	        this.sellPriceRate30 = source["sellPriceRate30"];
	        this.sellPriceRate90 = source["sellPriceRate90"];
	        this.sellPriceRate180 = source["sellPriceRate180"];
	        this.sellPriceRate365 = source["sellPriceRate365"];
	        this.statistic = source["statistic"];
	        this.rankNum = source["rankNum"];
	        this.rankNumChange = source["rankNumChange"];
	        this.turnoverNumber = source["turnoverNumber"];
	        this.turnoverAvgPrice = source["turnoverAvgPrice"];
	        this.minFloat = source["minFloat"];
	        this.maxFloat = source["maxFloat"];
	        this.buffId = source["buffId"];
	        this.yyypId = source["yyypId"];
	        this.c5Id = source["c5Id"];
	        this.igxeId = source["igxeId"];
	        this.ecoId = source["ecoId"];
	        this.ecoSkuId = source["ecoSkuId"];
	        this.defIndex = source["defIndex"];
	        this.paintIndex = source["paintIndex"];
	        this.bestBuyPlatform = source["bestBuyPlatform"];
	        this.bestBuyPrice = source["bestBuyPrice"];
	        this.bestSellPlatform = source["bestSellPlatform"];
	        this.bestSellPrice = source["bestSellPrice"];
	        this.maxSpread = source["maxSpread"];
	        this.maxSpreadRate = source["maxSpreadRate"];
	        this.isStarred = source["isStarred"];
	        this.rawJson = source["rawJson"];
	        this.csqaqUpdatedAt = source["csqaqUpdatedAt"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GoodsPriceHistory {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    goodId: number;
	    variantKey: string;
	    bestBuyPlatform: string;
	    bestBuyPrice: number;
	    bestSellPlatform: string;
	    bestSellPrice: number;
	    maxSpread: number;
	    maxSpreadRate: number;
	    rawJson: string;
	    recordedAt: string;

	    static createFrom(source: any = {}) {
	        return new GoodsPriceHistory(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.goodId = source["goodId"];
	        this.variantKey = source["variantKey"];
	        this.bestBuyPlatform = source["bestBuyPlatform"];
	        this.bestBuyPrice = source["bestBuyPrice"];
	        this.bestSellPlatform = source["bestSellPlatform"];
	        this.bestSellPrice = source["bestSellPrice"];
	        this.maxSpread = source["maxSpread"];
	        this.maxSpreadRate = source["maxSpreadRate"];
	        this.rawJson = source["rawJson"];
	        this.recordedAt = source["recordedAt"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TradeRecord {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    assetId?: string;
	    classId?: string;
	    instanceId?: string;
	    goodsId?: number;
	    csqaqGoodsId?: number;
	    marketHashName?: string;
	    itemName?: string;
	    iconUrl?: string;
	    paintWear?: number;
	    paintSeed?: number;
	    paintIndex?: number;
	    categoryGroup?: string;
	    exterior?: string;
	    rarity?: string;
	    weaponType?: string;
	    weaponName?: string;
	    quality?: string;
	    series?: string;
	    itemset?: string;
	    weaponCase?: string;
	    custom?: string;
	    stickers?: Sticker[];
	    keychains?: Keychain[];
	    tradableUnfrozenTime?: number;
	    accountId: number;
	    tradeType: string;
	    quantity: number;
	    unitPrice: number;
	    totalPrice: number;
	    fee: number;
	    tradeAt: number;
	    source: string;
	    state: string;
	    stateText: string;
	    transactTime?: number;
	    tradeOfferId: string;
	    externalId: string;
	    matchedBuyTradeId?: number;
	    consumedQuantity: number;
	    remark: string;
	
	    static createFrom(source: any = {}) {
	        return new TradeRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.assetId = source["assetId"];
	        this.classId = source["classId"];
	        this.instanceId = source["instanceId"];
	        this.goodsId = source["goodsId"];
	        this.csqaqGoodsId = source["csqaqGoodsId"];
	        this.marketHashName = source["marketHashName"];
	        this.itemName = source["itemName"];
	        this.iconUrl = source["iconUrl"];
	        this.paintWear = source["paintWear"];
	        this.paintSeed = source["paintSeed"];
	        this.paintIndex = source["paintIndex"];
	        this.categoryGroup = source["categoryGroup"];
	        this.exterior = source["exterior"];
	        this.rarity = source["rarity"];
	        this.weaponType = source["weaponType"];
	        this.weaponName = source["weaponName"];
	        this.quality = source["quality"];
	        this.series = source["series"];
	        this.itemset = source["itemset"];
	        this.weaponCase = source["weaponCase"];
	        this.custom = source["custom"];
	        this.stickers = this.convertValues(source["stickers"], Sticker);
	        this.keychains = this.convertValues(source["keychains"], Keychain);
	        this.tradableUnfrozenTime = source["tradableUnfrozenTime"];
	        this.accountId = source["accountId"];
	        this.tradeType = source["tradeType"];
	        this.quantity = source["quantity"];
	        this.unitPrice = source["unitPrice"];
	        this.totalPrice = source["totalPrice"];
	        this.fee = source["fee"];
	        this.tradeAt = source["tradeAt"];
	        this.source = source["source"];
	        this.state = source["state"];
	        this.stateText = source["stateText"];
	        this.transactTime = source["transactTime"];
	        this.tradeOfferId = source["tradeOfferId"];
	        this.externalId = source["externalId"];
	        this.matchedBuyTradeId = source["matchedBuyTradeId"];
	        this.consumedQuantity = source["consumedQuantity"];
	        this.remark = source["remark"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Keychain {
	    name?: string;
	    imageUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new Keychain(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.imageUrl = source["imageUrl"];
	    }
	}
	export class Sticker {
	    stickerId?: number;
	    slot?: number;
	    wear?: number;
	    name?: string;
	    imageUrl?: string;
	    referencePrice?: number;
	    offsetX?: number;
	    offsetY?: number;
	
	    static createFrom(source: any = {}) {
	        return new Sticker(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stickerId = source["stickerId"];
	        this.slot = source["slot"];
	        this.wear = source["wear"];
	        this.name = source["name"];
	        this.imageUrl = source["imageUrl"];
	        this.referencePrice = source["referencePrice"];
	        this.offsetX = source["offsetX"];
	        this.offsetY = source["offsetY"];
	    }
	}
	export class InventoryItem {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    assetId?: string;
	    classId?: string;
	    instanceId?: string;
	    goodsId?: number;
	    csqaqGoodsId?: number;
	    marketHashName?: string;
	    itemName?: string;
	    iconUrl?: string;
	    paintWear?: number;
	    paintSeed?: number;
	    paintIndex?: number;
	    categoryGroup?: string;
	    exterior?: string;
	    rarity?: string;
	    weaponType?: string;
	    weaponName?: string;
	    quality?: string;
	    series?: string;
	    itemset?: string;
	    weaponCase?: string;
	    custom?: string;
	    stickers?: Sticker[];
	    keychains?: Keychain[];
	    tradableUnfrozenTime?: number;
	    accountId: number;
	    buyTradeId: number;
	    quantity: number;
	    status: string;
	    listedPrice?: number;
	    listedAt?: number;
	    buyTrade?: TradeRecord;
	
	    static createFrom(source: any = {}) {
	        return new InventoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.assetId = source["assetId"];
	        this.classId = source["classId"];
	        this.instanceId = source["instanceId"];
	        this.goodsId = source["goodsId"];
	        this.csqaqGoodsId = source["csqaqGoodsId"];
	        this.marketHashName = source["marketHashName"];
	        this.itemName = source["itemName"];
	        this.iconUrl = source["iconUrl"];
	        this.paintWear = source["paintWear"];
	        this.paintSeed = source["paintSeed"];
	        this.paintIndex = source["paintIndex"];
	        this.categoryGroup = source["categoryGroup"];
	        this.exterior = source["exterior"];
	        this.rarity = source["rarity"];
	        this.weaponType = source["weaponType"];
	        this.weaponName = source["weaponName"];
	        this.quality = source["quality"];
	        this.series = source["series"];
	        this.itemset = source["itemset"];
	        this.weaponCase = source["weaponCase"];
	        this.custom = source["custom"];
	        this.stickers = this.convertValues(source["stickers"], Sticker);
	        this.keychains = this.convertValues(source["keychains"], Keychain);
	        this.tradableUnfrozenTime = source["tradableUnfrozenTime"];
	        this.accountId = source["accountId"];
	        this.buyTradeId = source["buyTradeId"];
	        this.quantity = source["quantity"];
	        this.status = source["status"];
	        this.listedPrice = source["listedPrice"];
	        this.listedAt = source["listedAt"];
	        this.buyTrade = this.convertValues(source["buyTrade"], TradeRecord);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InventoryProfit {
	    itemKey: string;
	    name: string;
	    quantity: number;
	    owned: number;
	    rented: number;
	    buyPrice?: number;
	    marketPrice?: number;
	    change?: number;
	    changeBp?: number;

	    static createFrom(source: any = {}) {
	        return new InventoryProfit(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemKey = source["itemKey"];
	        this.name = source["name"];
	        this.quantity = source["quantity"];
	        this.owned = source["owned"];
	        this.rented = source["rented"];
	        this.buyPrice = source["buyPrice"];
	        this.marketPrice = source["marketPrice"];
	        this.change = source["change"];
	        this.changeBp = source["changeBp"];
	    }
	}
	export class InventoryProfitSnapshot {
	    day: string;
	    syncedAt: number;
	    cost?: number;
	    marketValue?: number;
	    profit?: number;
	    profitBp?: number;
	    missingCost: number;

	    static createFrom(source: any = {}) {
	        return new InventoryProfitSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = source["day"];
	        this.syncedAt = source["syncedAt"];
	        this.cost = source["cost"];
	        this.marketValue = source["marketValue"];
	        this.profit = source["profit"];
	        this.profitBp = source["profitBp"];
	        this.missingCost = source["missingCost"];
	    }
	}
	export class InventoryProfitReport {
	    items: InventoryProfit[];
	    history: InventoryProfitSnapshot[];

	    static createFrom(source: any = {}) {
	        return new InventoryProfitReport(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], InventoryProfit);
	        this.history = this.convertValues(source["history"], InventoryProfitSnapshot);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

	export class LeaseAction {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    actionId: string;
	    runId: string;
	    accountId: number;
	    resourceKey: string;
	    itemName: string;
	    operation: string;
	    assetId: string;
	    receiptCommodityId: string;
	    policyRevision: number;
	    beforeJson: string;
	    desiredJson: string;
	    status: string;
	    reason: string;
	    attempts: number;
	    confirmedAt: number;

	    static createFrom(source: any = {}) {
	        return new LeaseAction(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.actionId = source["actionId"];
	        this.runId = source["runId"];
	        this.accountId = source["accountId"];
	        this.resourceKey = source["resourceKey"];
	        this.itemName = source["itemName"];
	        this.operation = source["operation"];
	        this.assetId = source["assetId"];
	        this.receiptCommodityId = source["receiptCommodityId"];
	        this.policyRevision = source["policyRevision"];
	        this.beforeJson = source["beforeJson"];
	        this.desiredJson = source["desiredJson"];
	        this.status = source["status"];
	        this.reason = source["reason"];
	        this.attempts = source["attempts"];
	        this.confirmedAt = source["confirmedAt"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LeaseDepositOverride {
	    assetId: string;
	    minBp: number;
	    maxBp: number;
	    positionBp: number;

	    static createFrom(source: any = {}) {
	        return new LeaseDepositOverride(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.assetId = source["assetId"];
	        this.minBp = source["minBp"];
	        this.maxBp = source["maxBp"];
	        this.positionBp = source["positionBp"];
	    }
	}
	export class LeasePolicy {
	    maxChangeBp: number;
	    rentRatioOverrides: Record<string, number>;
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    accountId: number;
	    scopeType: string;
	    scopeId: string;
	    revision: number;
	    mode: string;
	    enabled: boolean;
	    authListNormal: boolean;
	    authRepriceNormal: boolean;
	    authRepriceSublet: boolean;
	    authEnableSublet: boolean;
	    minRentBp: number;
	    includeNames: string;
	    excludeNames: string;
	    minDailyRentFen: number;
	    maxDailyRentFen: number;
	    coefficientBp: number;
	    pricingMode: string;
	    longEnabled: boolean;
	    longLeaseDays: number;
	    depositMinBp: number;
	    depositMaxBp: number;
	    depositOverrides: LeaseDepositOverride[];
	    depositPositionBp?: number;
	    maxDays: number;
	    compensationType?: number;
	    cycleMinutes: number;
	    timezone: string;
	    roundCap: number;
	    urgeIntervalMinutes: number;

	    static createFrom(source: any = {}) {
	        return new LeasePolicy(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxChangeBp = source["maxChangeBp"];
	        this.rentRatioOverrides = source["rentRatioOverrides"];
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.accountId = source["accountId"];
	        this.scopeType = source["scopeType"];
	        this.scopeId = source["scopeId"];
	        this.revision = source["revision"];
	        this.mode = source["mode"];
	        this.enabled = source["enabled"];
	        this.authListNormal = source["authListNormal"];
	        this.authRepriceNormal = source["authRepriceNormal"];
	        this.authRepriceSublet = source["authRepriceSublet"];
	        this.authEnableSublet = source["authEnableSublet"];
	        this.minRentBp = source["minRentBp"];
	        this.includeNames = source["includeNames"];
	        this.excludeNames = source["excludeNames"];
	        this.minDailyRentFen = source["minDailyRentFen"];
	        this.maxDailyRentFen = source["maxDailyRentFen"];
	        this.coefficientBp = source["coefficientBp"];
	        this.pricingMode = source["pricingMode"];
	        this.longEnabled = source["longEnabled"];
	        this.longLeaseDays = source["longLeaseDays"];
	        this.depositMinBp = source["depositMinBp"];
	        this.depositMaxBp = source["depositMaxBp"];
	        this.depositOverrides = this.convertValues(source["depositOverrides"], LeaseDepositOverride);
	        this.depositPositionBp = source["depositPositionBp"];
	        this.maxDays = source["maxDays"];
	        this.compensationType = source["compensationType"];
	        this.cycleMinutes = source["cycleMinutes"];
	        this.timezone = source["timezone"];
	        this.roundCap = source["roundCap"];
	        this.urgeIntervalMinutes = source["urgeIntervalMinutes"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LeaseTarget {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    accountId: number;
	    kind: string;
	    externalId: string;
	    assetId: string;
	    orderId: string;
	    commodityId: string;
	    templateId: string;
	    category: string;
	    channel: string;
	    eligible?: boolean;
	    expiresAt: number;
	    observedAt: number;
	    fingerprint: string;
	    lastConfirmedPrice: number;
	    firstConfirmedPrice: number;
	    firstConfirmedAt: number;
	    lastConfirmedLongPrice?: number;
	    firstConfirmedLongPrice?: number;
	    firstConfirmedLongAt: number;
	    lastPriceChangeAt: number;
	    autoListed: boolean;
	    pausedReason: string;
	    nextCheckAt: number;
	    lastUrgeAt: number;

	    static createFrom(source: any = {}) {
	        return new LeaseTarget(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.accountId = source["accountId"];
	        this.kind = source["kind"];
	        this.externalId = source["externalId"];
	        this.assetId = source["assetId"];
	        this.orderId = source["orderId"];
	        this.commodityId = source["commodityId"];
	        this.templateId = source["templateId"];
	        this.category = source["category"];
	        this.channel = source["channel"];
	        this.eligible = source["eligible"];
	        this.expiresAt = source["expiresAt"];
	        this.observedAt = source["observedAt"];
	        this.fingerprint = source["fingerprint"];
	        this.lastConfirmedPrice = source["lastConfirmedPrice"];
	        this.firstConfirmedPrice = source["firstConfirmedPrice"];
	        this.firstConfirmedAt = source["firstConfirmedAt"];
	        this.lastConfirmedLongPrice = source["lastConfirmedLongPrice"];
	        this.firstConfirmedLongPrice = source["firstConfirmedLongPrice"];
	        this.firstConfirmedLongAt = source["firstConfirmedLongAt"];
	        this.lastPriceChangeAt = source["lastPriceChangeAt"];
	        this.autoListed = source["autoListed"];
	        this.pausedReason = source["pausedReason"];
	        this.nextCheckAt = source["nextCheckAt"];
	        this.lastUrgeAt = source["lastUrgeAt"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LeaseTrendPoint {
	    AccountID: number;
	    Hour: number;
	    CollectedAt: number;
	    Orders: number;
	    RentCount: number;
	    ValueCount: number;
	    MatchedCount: number;
	    RentFen: number;
	    ValueFen: number;
	    Permille?: number;

	    static createFrom(source: any = {}) {
	        return new LeaseTrendPoint(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.AccountID = source["AccountID"];
	        this.Hour = source["Hour"];
	        this.CollectedAt = source["CollectedAt"];
	        this.Orders = source["Orders"];
	        this.RentCount = source["RentCount"];
	        this.ValueCount = source["ValueCount"];
	        this.MatchedCount = source["MatchedCount"];
	        this.RentFen = source["RentFen"];
	        this.ValueFen = source["ValueFen"];
	        this.Permille = source["Permille"];
	    }
	}
	export class RentalRecord {
	    ID: number;
	    // Go type: time
	    CreatedAt: any;
	    // Go type: time
	    UpdatedAt: any;
	    // Go type: gorm
	    DeletedAt: any;
	    accountId: number;
	    assetId: string;
	    itemName: string;
	    income: number;
	    durationDays: number;
	    startAt: number;
	    endAt: number;
	    externalId: string;
	
	    static createFrom(source: any = {}) {
	        return new RentalRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.CreatedAt = this.convertValues(source["CreatedAt"], null);
	        this.UpdatedAt = this.convertValues(source["UpdatedAt"], null);
	        this.DeletedAt = this.convertValues(source["DeletedAt"], null);
	        this.accountId = source["accountId"];
	        this.assetId = source["assetId"];
	        this.itemName = source["itemName"];
	        this.income = source["income"];
	        this.durationDays = source["durationDays"];
	        this.startAt = source["startAt"];
	        this.endAt = source["endAt"];
	        this.externalId = source["externalId"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace orm {

	export class GoodsPriceFilter {
	    BuyPriceMin?: number;
	    BuyPriceMax?: number;
	    SellPriceMin?: number;
	    SellPriceMax?: number;
	    SpreadMin?: number;
	    SpreadMax?: number;
	    SpreadRateMin?: number;
	    SpreadRateMax?: number;
	    SellNumMin?: number;
	    BuyNumMin?: number;
	    LeaseAnnualMin?: number;
	    LeaseAnnualMax?: number;
	    LeaseNumMin?: number;
	    Types: string[];
	    Rarities: string[];
	    Exteriors: string[];
	    IsStarred?: boolean;
	    SortBy: string;
	    SortDir: string;
	    Page: number;
	    PageSize: number;

	    static createFrom(source: any = {}) {
	        return new GoodsPriceFilter(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.BuyPriceMin = source["BuyPriceMin"];
	        this.BuyPriceMax = source["BuyPriceMax"];
	        this.SellPriceMin = source["SellPriceMin"];
	        this.SellPriceMax = source["SellPriceMax"];
	        this.SpreadMin = source["SpreadMin"];
	        this.SpreadMax = source["SpreadMax"];
	        this.SpreadRateMin = source["SpreadRateMin"];
	        this.SpreadRateMax = source["SpreadRateMax"];
	        this.SellNumMin = source["SellNumMin"];
	        this.BuyNumMin = source["BuyNumMin"];
	        this.LeaseAnnualMin = source["LeaseAnnualMin"];
	        this.LeaseAnnualMax = source["LeaseAnnualMax"];
	        this.LeaseNumMin = source["LeaseNumMin"];
	        this.Types = source["Types"];
	        this.Rarities = source["Rarities"];
	        this.Exteriors = source["Exteriors"];
	        this.IsStarred = source["IsStarred"];
	        this.SortBy = source["SortBy"];
	        this.SortDir = source["SortDir"];
	        this.Page = source["Page"];
	        this.PageSize = source["PageSize"];
	    }
	}
	export class GoodsPriceQueryResult {
	    Items: model.GoodsPrice[];
	    Total: number;

	    static createFrom(source: any = {}) {
	        return new GoodsPriceQueryResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Items = this.convertValues(source["Items"], model.GoodsPrice);
	        this.Total = source["Total"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace platform {
	
	export class DepositRange {
	    MinFen: number;
	    MaxFen: number;
	    StepFen: number;
	    OriginFen: number;

	    static createFrom(source: any = {}) {
	        return new DepositRange(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.MinFen = source["MinFen"];
	        this.MaxFen = source["MaxFen"];
	        this.StepFen = source["StepFen"];
	        this.OriginFen = source["OriginFen"];
	    }
	}
	export class LeaseOrderSummary {
	    Orders: number;
	    RentFen: number;
	    ValueFen: number;

	    static createFrom(source: any = {}) {
	        return new LeaseOrderSummary(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Orders = source["Orders"];
	        this.RentFen = source["RentFen"];
	        this.ValueFen = source["ValueFen"];
	    }
	}
	export class PriceInfo {
	    marketHashName: string;
	    buffPrice: number;
	    buffVolume: number;
	    youpinPrice: number;
	    youpinVolume: number;
	    steamPrice: number;
	    steamVolume: number;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new PriceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.marketHashName = source["marketHashName"];
	        this.buffPrice = source["buffPrice"];
	        this.buffVolume = source["buffVolume"];
	        this.youpinPrice = source["youpinPrice"];
	        this.youpinVolume = source["youpinVolume"];
	        this.steamPrice = source["steamPrice"];
	        this.steamVolume = source["steamVolume"];
	        this.updatedAt = source["updatedAt"];
	    }
	}

}

export namespace pnl {
	
	export class MonthlyPLView {
	    month: string;
	    netPl: number;
	
	    static createFrom(source: any = {}) {
	        return new MonthlyPLView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.month = source["month"];
	        this.netPl = source["netPl"];
	    }
	}
	export class PnlSummaryView {
	    totalTrades: number;
	    totalGrossPl: number;
	    totalFee: number;
	    totalNetPl: number;
	
	    static createFrom(source: any = {}) {
	        return new PnlSummaryView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalTrades = source["totalTrades"];
	        this.totalGrossPl = source["totalGrossPl"];
	        this.totalFee = source["totalFee"];
	        this.totalNetPl = source["totalNetPl"];
	    }
	}

}

export namespace sync {
	
	export class SyncResult {
	    NewTrades: number;
	    NewPnl: number;
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new SyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.NewTrades = source["NewTrades"];
	        this.NewPnl = source["NewPnl"];
	        this.warnings = source["warnings"];
	    }
	}

}

export namespace trade {
	
	export class CompletedTradeView {
	    itemName: string;
	    exterior: string;
	    paintWear: number;
	    quantity: number;
	    grossPl: number;
	    totalFee: number;
	    netPl: number;
	    sellTrade: model.TradeRecord;
	    buyTrade: model.TradeRecord;
	
	    static createFrom(source: any = {}) {
	        return new CompletedTradeView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.exterior = source["exterior"];
	        this.paintWear = source["paintWear"];
	        this.quantity = source["quantity"];
	        this.grossPl = source["grossPl"];
	        this.totalFee = source["totalFee"];
	        this.netPl = source["netPl"];
	        this.sellTrade = this.convertValues(source["sellTrade"], model.TradeRecord);
	        this.buyTrade = this.convertValues(source["buyTrade"], model.TradeRecord);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CompletedTradesSummary {
	    totalTrades: number;
	    totalGrossPl: number;
	    totalFee: number;
	    totalNetPl: number;
	
	    static createFrom(source: any = {}) {
	        return new CompletedTradesSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalTrades = source["totalTrades"];
	        this.totalGrossPl = source["totalGrossPl"];
	        this.totalFee = source["totalFee"];
	        this.totalNetPl = source["totalNetPl"];
	    }
	}
	export class DailySellItem {
	    itemName: string;
	    exterior: string;
	    quantity: number;
	    buyPrice: number;
	    sellPrice: number;
	    totalFee: number;
	    profit: number;
	    platform: string;
	
	    static createFrom(source: any = {}) {
	        return new DailySellItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.exterior = source["exterior"];
	        this.quantity = source["quantity"];
	        this.buyPrice = source["buyPrice"];
	        this.sellPrice = source["sellPrice"];
	        this.totalFee = source["totalFee"];
	        this.profit = source["profit"];
	        this.platform = source["platform"];
	    }
	}
	export class DailySellGroup {
	    date: string;
	    dayOfWeek: string;
	    items: DailySellItem[];
	    totalCount: number;
	    totalProfit: number;
	    totalFee: number;
	
	    static createFrom(source: any = {}) {
	        return new DailySellGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.dayOfWeek = source["dayOfWeek"];
	        this.items = this.convertValues(source["items"], DailySellItem);
	        this.totalCount = source["totalCount"];
	        this.totalProfit = source["totalProfit"];
	        this.totalFee = source["totalFee"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class DailySellMonthGroup {
	    month: string;
	    dayGroups: DailySellGroup[];
	    totalCount: number;
	    totalProfit: number;
	    totalFee: number;
	
	    static createFrom(source: any = {}) {
	        return new DailySellMonthGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.month = source["month"];
	        this.dayGroups = this.convertValues(source["dayGroups"], DailySellGroup);
	        this.totalCount = source["totalCount"];
	        this.totalProfit = source["totalProfit"];
	        this.totalFee = source["totalFee"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DailySellPaginated {
	    months: DailySellMonthGroup[];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new DailySellPaginated(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.months = this.convertValues(source["months"], DailySellMonthGroup);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TradeGroup {
	    itemName: string;
	    exterior: string;
	    csqaqGoodsId?: number;
	    marketHashName: string;
	    count: number;
	    totalQuantity: number;
	    totalBuyPrice: number;
	    totalSellPrice: number;
	    totalGrossPl: number;
	    totalFee: number;
	    totalNetPl: number;
	    marketPrice?: number;
	    marketTotal?: number;
	    postTradePl?: number;
	    trades: CompletedTradeView[];
	
	    static createFrom(source: any = {}) {
	        return new TradeGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.exterior = source["exterior"];
	        this.csqaqGoodsId = source["csqaqGoodsId"];
	        this.marketHashName = source["marketHashName"];
	        this.count = source["count"];
	        this.totalQuantity = source["totalQuantity"];
	        this.totalBuyPrice = source["totalBuyPrice"];
	        this.totalSellPrice = source["totalSellPrice"];
	        this.totalGrossPl = source["totalGrossPl"];
	        this.totalFee = source["totalFee"];
	        this.totalNetPl = source["totalNetPl"];
	        this.marketPrice = source["marketPrice"];
	        this.marketTotal = source["marketTotal"];
	        this.postTradePl = source["postTradePl"];
	        this.trades = this.convertValues(source["trades"], CompletedTradeView);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PaginatedGroups {
	    groups: TradeGroup[];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new PaginatedGroups(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.groups = this.convertValues(source["groups"], TradeGroup);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

