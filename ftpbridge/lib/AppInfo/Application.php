<?php
declare(strict_types=1);

namespace OCA\FtpBridge\AppInfo;

use OCA\FtpBridge\Listener\EmptyDirectory;
use OCA\FtpBridge\Service\Policy;
use OCP\AppFramework\App;
use OCP\AppFramework\Bootstrap\IBootContext;
use OCP\AppFramework\Bootstrap\IBootstrap;
use OCP\AppFramework\Bootstrap\IRegistrationContext;
use OCP\Files\Events\Node\BeforeNodeDeletedEvent;

final class Application extends App implements IBootstrap {
    public function __construct(array $params = []) {
        parent::__construct(Policy::APP, $params);
    }

    public function register(IRegistrationContext $context): void {
        $context->registerEventListener(BeforeNodeDeletedEvent::class, EmptyDirectory::class, 100);
    }

    public function boot(IBootContext $context): void {}
}
