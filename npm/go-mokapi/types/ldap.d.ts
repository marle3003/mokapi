/**
 * Specifies the portion of the target subtree that is considered by a search.
 * The values are the ones of the `scope` field of a search request.
 */
export enum SearchScope {
    /** Only the entry specified as the search base is considered. */
    BaseObject = 0,

    /** Only the immediate children of the entry specified as the search base are considered. */
    SingleLevel = 1,

    /** The entry specified as the search base and all of its subordinates to any depth. */
    WholeSubtree = 2,
}

/**
 * LDAP result codes (RFC 4511) to use as `status` in LDAP event handlers.
 * Plain numbers work as well.
 * @example
 * import { app } from 'mokapi'
 * import { ResultCode } from 'mokapi/ldap'
 * export default function() {
 *   app.ldap().bind((req, res) => {
 *     res.status = ResultCode.InvalidCredentials
 *     res.message = 'account locked'
 *   })
 * }
 */
export enum ResultCode {
    /** The operation completed successfully. */
    Success = 0,

    /** The operation could not be processed because it wasn't in the expected order relative to other operations on the same connection. */
    OperationsError = 1,

    /** There was a problem with the client's use of the LDAP protocol. */
    ProtocolError = 2,

    /** The number of entries that would be returned by the search exceeds the upper bound for that operation. */
    SizeLimitExceeded = 4,

    /** The compare operation completed and the assertion is false. */
    CompareFalse = 5,

    /** The compare operation completed and the assertion is true. */
    CompareTrue = 6,

    /** The requested authentication method is not supported. */
    AuthMethodNotSupported = 7,

    /** The operation violates a constraint of the directory, e.g. a value that is not allowed. */
    ConstraintViolation = 19,

    /** The target entry does not exist. */
    NoSuchObject = 32,

    /** The bind failed because the credentials are wrong. */
    InvalidCredentials = 49,

    /** The client is not allowed to perform the operation. */
    InsufficientAccessRights = 50,

    /** The server is too busy to process the operation. */
    Busy = 51,

    /** The server is shutting down or a component is not available. */
    Unavailable = 52,

    /** The server refuses to perform the operation. */
    UnwillingToPerform = 53,

    /** The operation violates the object class rules of the schema. */
    ObjectClassViolation = 65,

    /** The entry to add already exists. */
    EntryAlreadyExists = 68,

    /** The operation can't be canceled. */
    CannotCancel = 121,
}
