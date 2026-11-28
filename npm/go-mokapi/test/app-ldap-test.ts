import { app, LdapRouter, LdapBindRequest, LdapModifyRequest, LdapAddRequest, LdapResponse, LdapSearchResponse } from "mokapi";
import { ResultCode, SearchScope } from "mokapi/ldap";

const router: LdapRouter = app.ldap();
const scoped: LdapRouter = app.api("Company LDAP").ldap();
const people: LdapRouter = scoped.dn("ou=people,dc=example,dc=com");

router.bind((req: LdapBindRequest, res: LdapResponse) => {
    const api: string = req.api;
    const dn: string = req.dn;
    const password: string = req.password;
    res.status = ResultCode.InvalidCredentials;
    res.message = "account locked";
    // @ts-expect-error
    req.dn = "";
    // @ts-expect-error
    req.password = "";
});
router.bind((req, res) => {
    const status: number = res.status;
    // @ts-expect-error
    res.status = "49";
});

router.search((req, res) => {
    const api: string = req.api;
    const base: string = req.baseDN;
    const typesOnly: boolean = req.typesOnly;
    const wholeSubtree: boolean = req.scope === SearchScope.WholeSubtree;
    const results: LdapSearchResponse = res;
    res.results = [{ dn: "cn=bob", attributes: { mail: ["bob@example.com"] } }];
    res.status = ResultCode.Success;
    // @ts-expect-error
    req.api = "";
});

router.compare((req, res) => {
    const attribute: string = req.attribute;
    const value: string = req.value;
    res.status = req.value === "x" ? ResultCode.CompareTrue : ResultCode.CompareFalse;
});

router.add((req: LdapAddRequest, res) => {
    const types: string[] = req.attributes.map(a => a.type);
    const values: readonly string[] = req.attributes[0].values;
    res.status = ResultCode.EntryAlreadyExists;
    // @ts-expect-error
    req.attributes = [];
});

router.modify((req: LdapModifyRequest, res) => {
    for (const change of req.changes) {
        const operation: "add" | "delete" | "replace" = change.operation;
        const attribute: string = change.attribute;
        // @ts-expect-error
        const wrong: "remove" = change.operation;
    }
    // @ts-expect-error
    req.changes[0].operation = "replace";
});

router.delete((req, res) => {
    const dn: string = req.dn;
    res.status = ResultCode.InsufficientAccessRights;
    res.message = "not allowed";
});

router.modifyDn((req, res) => {
    const newRdn: string = req.newRdn;
    const deleteOldRdn: boolean = req.deleteOldRdn;
    const newSuperior: string = req.newSuperior;
    res.status = ResultCode.UnwillingToPerform;
});

// every method returns the router and handlers can be async
people
    .bind(async (req, res) => {})
    .search((req, res) => {})
    .compare((req, res) => {})
    .add((req, res) => {})
    .modify((req, res) => {})
    .delete((req, res) => {})
    .modifyDn((req, res) => {})
    .dn("ou=admins,ou=people,dc=example,dc=com")
    .bind(() => {});

// opts
router.bind(() => {}, { priority: 1, tags: { name: "locked account" }, track: true });
router.modify(() => {}, { track: (req, res) => req.changes.length > 0 });
router.search(() => {}, { track: (req, res) => res.results.length > 0 });
// @ts-expect-error
router.bind(() => {}, { priority: "high" });
// @ts-expect-error
router.bind(() => {}, { track: (req: LdapModifyRequest) => true });

// the handler must match the operation
// @ts-expect-error
router.bind((req: LdapModifyRequest) => {});
// @ts-expect-error
router.dn(1);
// @ts-expect-error
router.unbind(() => {});
// @ts-expect-error
router.api("Company LDAP");

// plain numbers work as status
router.bind((req, res) => { res.status = 49; });

// mokapi/ldap
const scope: SearchScope = SearchScope.SingleLevel;
const code: ResultCode = ResultCode.Busy;
