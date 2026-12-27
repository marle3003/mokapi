import { every, cron } from 'mokapi';

// The housekeeping of the shop. The jobs have a name of their own, because all three share this file.
export default function() {
    // Runs every second and stops after six runs, so the recording has its runs, one failure and a finished job without
    // waiting. The third run fails like a warehouse that doesn't answer. It logs an error instead of throwing one, because
    // the message of a thrown error carries the path of the script on the machine that made the recording. The first run
    // waits for the first interval: the jobs of a script share one log, so a run that starts together with the cleanup
    // would get its lines.
    let sync = 0;
    every('1s', () => {
        sync++;
        console.log(`syncing stock of 412 products with the warehouse (run ${sync})`);
        if (sync === 3) {
            console.error('warehouse API did not answer within 5000 ms');
            return;
        }
        console.log('stock of 412 products is up to date');
    }, { times: 6, skipImmediateFirstRun: true, tags: { name: 'stock sync' } });

    // Runs once when the script starts and is due again in an hour: a scheduled job with a warning.
    every('1h', () => {
        console.warn('2 carts are locked by a payment in progress and were skipped');
        console.log('removed 14 carts that were not touched for 24 hours');
    }, { tags: { name: 'cleanup carts', team: 'shop' } });

    // Not run yet: cron waits for its first match.
    cron('0 2 * * *', () => {
        console.log('sales report of yesterday sent to finance@shop.example');
    }, { tags: { name: 'nightly report' } });
}
