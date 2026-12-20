<?php
declare(strict_types=1);

namespace OCA\FtpBridge\Listener;

use OCP\EventDispatcher\Event;
use OCP\EventDispatcher\IEventListener;
use OCP\Exceptions\AbortedEventException;
use OCP\Files\Events\Node\BeforeNodeDeletedEvent;
use OCP\Files\Folder;
use OCP\IRequest;

/** @implements IEventListener<BeforeNodeDeletedEvent> */
final class EmptyDirectory implements IEventListener {
    public function __construct(private IRequest $request) {}

    public function handle(Event $event): void {
        $expected = $this->request->getHeader('X-FTPBridge-RMD');
        if ($expected === '' || !($event instanceof BeforeNodeDeletedEvent)) {
            return;
        }
        // SabreDAV's If-Match checks ETags only on files, not collections.
        $node = $event->getNode();
        if (!($node instanceof Folder) || !$node->isReadable()
            || '"' . $node->getEtag() . '"' !== $expected || $node->getDirectoryListing() !== []) {
            throw new AbortedEventException('FTPS directory changed or is not empty');
        }
    }
}
