import { collectDashboard } from './collect-dashboard.ts';
import { driveAll } from './drive-all.ts';
import { closeKafka } from './drive-kafka.ts';
import { collectBruno } from './bruno.ts';

async function main() {
    try {
        await driveAll();

        await collectDashboard();
        await collectBruno();

    } catch (err) {
        console.error('❌ Failed to generate demo data')
        console.error(err)
        process.exitCode = 1
    } finally {
        await closeKafka();
    }

    process.exit()
}

await main()